import { describe, expect, it, vi } from "vitest";
import type * as models from "../bindings/github.com/SrZafkiell/hopdeck/models";
import { toSnapshot } from "./decks";

// toSnapshot needs no Go side; the mocks only keep the real bindings and runtime from
// loading.
vi.mock("../bindings/github.com/SrZafkiell/hopdeck", () => ({
  DeckService: {},
}));
vi.mock("@wailsio/runtime", () => ({ Events: { On: vi.fn() }, Clipboard: {} }));

describe("toSnapshot", () => {
  it("turns the empty lists that Go sends as null into empty lists", () => {
    // Go sends an empty list as null, which the generated types do not admit.
    const model = {
      folder: "/home/example/.config/Hopdeck/decks",
      error: "",
      notice: "",
      decks: [
        {
          file: "team.hopdeck.yaml",
          name: "Team databases",
          profile: "",
          suggestedProfile: "",
          problems: null,
          tunnels: null,
        },
      ],
    } as unknown as models.Snapshot;

    const deck = toSnapshot(model).decks[0];

    expect(deck.problems).toEqual([]);
    expect(deck.tunnels).toEqual([]);
    expect(
      toSnapshot({ ...model, decks: null } as unknown as models.Snapshot).decks,
    ).toEqual([]);
  });

  it("keeps every state the window knows and shows any other as not connected", () => {
    const states = [
      "idle",
      "checking",
      "starting",
      "connected",
      "reconnecting",
      "failed",
      "",
      "Connected",
      "connected ",
    ];
    const model: models.Snapshot = {
      folder: "",
      error: "",
      notice: "",
      decks: [
        {
          file: "team.hopdeck.yaml",
          name: "Team databases",
          profile: "",
          suggestedProfile: "",
          problems: [],
          tunnels: states.map((state, index) => ({
            id: `team.hopdeck.yaml/t${index}`,
            name: `t${index}`,
            deck: "Team databases",
            deckFile: "team.hopdeck.yaml",
            region: "us-east-1",
            jumpHost: "i-1234567890abcdef0",
            remoteHost: "",
            remotePort: 22,
            localPort: 10022,
            deckPort: 10022,
            profile: null,
            state,
            reason: "",
          })),
        },
      ],
    };

    expect(toSnapshot(model).decks[0].tunnels.map((t) => t.state)).toEqual([
      "idle",
      "checking",
      "starting",
      "connected",
      "reconnecting",
      "failed",
      "idle",
      "idle",
      "idle",
    ]);
  });
});
