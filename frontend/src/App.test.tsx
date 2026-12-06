import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  within,
} from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type * as models from "../bindings/github.com/SrZafkiell/hopdeck/models";
import App from "./App";

// The Go side, played by the test. The window reaches Go in two ways only: the
// generated DeckService bindings, and the events of the Wails runtime. Both are mocked,
// so App and every component below it run for real against what the test answers.
const go = vi.hoisted(() => {
  const listeners = new Map<string, (event: { data: unknown }) => void>();
  return {
    listeners,
    service: {
      Snapshot: vi.fn(),
      Profiles: vi.fn(),
      CheckProfile: vi.fn(),
      ChooseProfile: vi.fn(),
      CheckPort: vi.fn(),
      ChoosePort: vi.fn(),
      Connect: vi.fn(),
      Disconnect: vi.fn(),
      OpenDecksFolder: vi.fn(),
      ChooseDeckToImport: vi.fn(),
      ImportDeck: vi.fn(),
      CancelImport: vi.fn(),
    },
    events: {
      On: vi.fn((name: string, handler: (event: { data: unknown }) => void) => {
        listeners.set(name, handler);
        return () => listeners.delete(name);
      }),
    },
    clipboard: { SetText: vi.fn() },
  };
});

vi.mock("../bindings/github.com/SrZafkiell/hopdeck", () => ({
  DeckService: go.service,
}));
vi.mock("@wailsio/runtime", () => ({
  Events: go.events,
  Clipboard: go.clipboard,
}));

// Made-up values only: the documented example instance ID, a host name of the reserved
// example domain, and a folder of a made-up user.
const folder = "/home/example/.config/Hopdeck/decks";

function tunnel(
  name: string,
  state: string,
  more: Partial<models.TunnelView> = {},
): models.TunnelView {
  return {
    id: `team.hopdeck.yaml/${name}`,
    name,
    deck: "Team databases",
    deckFile: "team.hopdeck.yaml",
    region: "us-east-1",
    jumpHost: "i-1234567890abcdef0",
    remoteHost: "db.example.internal",
    remotePort: 5432,
    localPort: 15432,
    deckPort: 15432,
    profile: null,
    state,
    reason: "",
    ...more,
  };
}

function deck(more: Partial<models.DeckFile> = {}): models.DeckFile {
  return {
    file: "team.hopdeck.yaml",
    name: "Team databases",
    profile: "",
    suggestedProfile: "",
    problems: [],
    tunnels: [tunnel("orders-db", "idle"), tunnel("billing-db", "connected")],
    ...more,
  };
}

function snapshot(more: Partial<models.Snapshot> = {}): models.Snapshot {
  return { folder, error: "", notice: "", decks: [], ...more };
}

/** Renders the window once the Go side has answered with the snapshot. */
async function renderWith(answer: models.Snapshot) {
  go.service.Snapshot.mockResolvedValue(answer);
  render(<App />);
  // The first snapshot arrives after the window has painted once.
  await act(async () => {});
}

function statusBar() {
  return within(screen.getByRole("contentinfo"));
}

beforeEach(() => {
  vi.clearAllMocks();
  go.listeners.clear();
  go.service.Profiles.mockResolvedValue({ error: "", profiles: [] });
  go.service.CheckPort.mockResolvedValue({
    port: 15432,
    free: true,
    reason: "",
    suggestion: 0,
  });
});

afterEach(cleanup);

describe("the window with no deck file", () => {
  it("shows the empty state with the decks folder and its two buttons", async () => {
    await renderWith(snapshot());

    expect(
      screen.getByRole("heading", { name: "No deck files yet" }),
    ).toBeTruthy();
    expect(screen.getByText(folder)).toBeTruthy();
    expect(screen.getByText("No tunnels yet.")).toBeTruthy();
    expect(screen.getByRole("button", { name: /import/i })).toBeTruthy();
    expect(
      screen.getByRole("button", { name: "Open the decks folder" }),
    ).toBeTruthy();
    expect(statusBar().getByText("No deck files loaded")).toBeTruthy();
    expect(statusBar().getByText("0 connected")).toBeTruthy();
  });

  it("says why when the decks folder cannot be read", async () => {
    await renderWith(snapshot({ error: "access is denied" }));

    expect(
      screen.getByText("The decks folder cannot be read: access is denied"),
    ).toBeTruthy();
    expect(
      statusBar().getByText("The decks folder cannot be read"),
    ).toBeTruthy();
  });

  it("asks the Go side for the snapshot and listens for its changes", async () => {
    await renderWith(snapshot());

    expect(go.service.Snapshot).toHaveBeenCalledTimes(1);
    expect([...go.listeners.keys()].sort()).toEqual([
      "decks",
      "import-preview",
    ]);
  });
});

describe("the window with a list of tunnels", () => {
  it("lists every tunnel with its deck and its state", async () => {
    await renderWith(snapshot({ decks: [deck()] }));

    const options = screen.getAllByRole("option");
    expect(options.map((option) => option.textContent)).toEqual([
      "orders-dbTeam databasesNot connected",
      "billing-dbTeam databasesConnected",
    ]);
    expect(
      screen.getByText("Select a tunnel in the list to see where it goes."),
    ).toBeTruthy();
    expect(screen.queryByText("No deck files yet")).toBeNull();
    expect(statusBar().getByText("2 tunnels from 1 deck file")).toBeTruthy();
    expect(statusBar().getByText("1 connected")).toBeTruthy();
  });

  it("shows where a selected tunnel goes, and asks Go only about that tunnel", async () => {
    await renderWith(snapshot({ decks: [deck()] }));

    fireEvent.click(screen.getByRole("option", { name: /orders-db/ }));
    await act(async () => {});

    expect(screen.getByRole("option", { name: /orders-db/ }).ariaSelected).toBe(
      "true",
    );
    expect(
      screen.getByRole("heading", { level: 2, name: "orders-db" }),
    ).toBeTruthy();
    expect(go.service.CheckPort).toHaveBeenCalledWith(
      "team.hopdeck.yaml",
      "orders-db",
    );
    expect(go.service.Connect).not.toHaveBeenCalled();
  });

  it("moves the selection with the keyboard", async () => {
    await renderWith(snapshot({ decks: [deck()] }));
    const list = screen.getByRole("listbox", { name: "Tunnels" });

    fireEvent.keyDown(list, { key: "End" });
    expect(
      screen.getByRole("option", { name: /billing-db/ }).ariaSelected,
    ).toBe("true");
    fireEvent.keyDown(list, { key: "ArrowUp" });
    expect(screen.getByRole("option", { name: /orders-db/ }).ariaSelected).toBe(
      "true",
    );
    expect(list.getAttribute("aria-activedescendant")).toBe("tunnel-option-0");
    await act(async () => {});
  });

  it("gives a deck file that cannot be read a row of its own, with its problems", async () => {
    const broken = deck({
      file: "broken.hopdeck.yaml",
      name: "",
      tunnels: [],
      problems: [
        { line: 7, field: "tunnels[0].remote.port", text: "must be a number" },
      ],
    });
    await renderWith(snapshot({ decks: [deck(), broken] }));

    fireEvent.click(
      screen.getByRole("option", { name: /broken.hopdeck.yaml/ }),
    );

    expect(
      screen.getByRole("option", { name: /broken.hopdeck.yaml/ }).textContent,
    ).toBe("broken.hopdeck.yamlDeck fileCannot be read");
    expect(
      screen.getByText("Line 7, tunnels[0].remote.port: must be a number"),
    ).toBeTruthy();
    expect(
      statusBar().getByText(
        "2 tunnels from 1 deck file, 1 deck file cannot be read",
      ),
    ).toBeTruthy();
  });

  it("follows the changes the Go side reports", async () => {
    await renderWith(snapshot());
    expect(screen.getByText("No deck files yet")).toBeTruthy();

    await act(async () => {
      go.listeners.get("decks")?.({ data: snapshot({ decks: [deck()] }) });
    });

    expect(screen.getAllByRole("option")).toHaveLength(2);
    expect(screen.queryByText("No deck files yet")).toBeNull();
  });

  it("does not trust a state the window does not know", async () => {
    await renderWith(
      snapshot({ decks: [deck({ tunnels: [tunnel("orders-db", "hacked")] })] }),
    );

    expect(screen.getByRole("option", { name: /orders-db/ }).textContent).toBe(
      "orders-dbTeam databasesNot connected",
    );
  });
});
