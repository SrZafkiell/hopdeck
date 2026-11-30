import { Clipboard, Events } from "@wailsio/runtime";
import { DeckService } from "../bindings/github.com/SrZafkiell/hopdeck";
import type * as models from "../bindings/github.com/SrZafkiell/hopdeck/models";
import {
  kindLabels,
  stateLabels,
  type FolderSource,
  type IdentityState,
  type ImportPreview,
  type ImportSource,
  type ImportStatus,
  type PortSource,
  type ProfileKind,
  type ProfileSource,
  type Snapshot,
  type TunnelSource,
  type TunnelState,
} from "./types";

// The bridge to the Go side: the decks folder as it is now, then every change the Go
// side reports. Returns a function that stops listening.
export function watchDecks(onChange: (snapshot: Snapshot) => void): () => void {
  let active = true;
  DeckService.Snapshot()
    .then((model) => {
      if (active) {
        onChange(toSnapshot(model));
      }
    })
    .catch(() => {
      // Without the Go side, as on the plain dev server, the window stays empty.
    });
  const stop = Events.On("decks", (event) => onChange(toSnapshot(event.data)));
  return () => {
    active = false;
    stop();
  };
}

// toSnapshot turns the generated model into the window's own types. Go sends empty lists
// as null, and an unknown state is shown as idle rather than trusted.
export function toSnapshot(model: models.Snapshot): Snapshot {
  return {
    folder: model.folder,
    error: model.error,
    notice: model.notice,
    decks: (model.decks ?? []).map((deck) => ({
      file: deck.file,
      name: deck.name,
      profile: deck.profile,
      suggestedProfile: deck.suggestedProfile,
      problems: deck.problems ?? [],
      tunnels: (deck.tunnels ?? []).map((tunnel) => ({
        ...tunnel,
        state: toState(tunnel.state),
      })),
    })),
  };
}

// goProfiles lists the AWS profiles of this computer and sends a choice to the Go side,
// which keeps it in the settings and answers with a new snapshot.
export const goProfiles: ProfileSource = {
  async list() {
    const model = await DeckService.Profiles();
    return {
      error: model.error,
      profiles: (model.profiles ?? []).map((profile) => ({
        name: profile.name,
        kind: toKind(profile.kind),
      })),
    };
  },
  async choose(deckFile, profile) {
    await DeckService.ChooseProfile(deckFile, profile);
  },
  async check(profile, region) {
    const view = await DeckService.CheckProfile(profile, region);
    return { ...view, state: toIdentityState(view.state) };
  },
};

// goPorts checks a tunnel's local port on this computer and sends a port picked for
// this computer to the Go side, which keeps it in the settings and answers with a new
// snapshot.
export const goPorts: PortSource = {
  async check(tunnel) {
    const view = await DeckService.CheckPort(tunnel.deckFile, tunnel.name);
    return {
      port: view.port,
      free: view.free,
      reason: view.reason,
      suggestion: view.suggestion,
    };
  },
  async choose(tunnel, port) {
    await DeckService.ChoosePort(tunnel.deckFile, tunnel.name, port);
  },
};

// goTunnels asks the Go side to connect or disconnect a tunnel. The Go side answers at
// once and reports the tunnel's progress in the snapshots. The local address goes to the
// system clipboard through the Wails runtime.
export const goTunnels: TunnelSource = {
  async connect(tunnel) {
    await DeckService.Connect(tunnel.deckFile, tunnel.name);
  },
  async disconnect(tunnel) {
    await DeckService.Disconnect(tunnel.deckFile, tunnel.name);
  },
  async copy(text) {
    await Clipboard.SetText(text);
  },
};

// goFolder asks the Go side to open the decks folder in the system's file manager. The
// call names no folder: the Go side opens its own and nothing else.
export const goFolder: FolderSource = {
  async open() {
    await DeckService.OpenDecksFolder();
  },
};

// goImport previews a deck file chosen in the system's file dialog or dropped on the
// window, and asks the Go side to add it once the person accepts. The window never
// names a file to read or to add: the Go side reads the file for the preview and adds
// exactly those bytes for the token of that preview.
export const goImport: ImportSource = {
  async choose() {
    return toPreview(await DeckService.ChooseDeckToImport());
  },
  async accept(token) {
    return await DeckService.ImportDeck(token);
  },
  async cancel() {
    await DeckService.CancelImport();
  },
  onDrop(handler) {
    return Events.On("import-preview", (event) =>
      handler(toPreview(event.data)),
    );
  },
};

const importStatuses: ImportStatus[] = [
  "ready",
  "replaces",
  "unchanged",
  "refused",
  "cancelled",
];

// toPreview turns the generated model into the window's own type. An unknown status is
// shown as refused rather than trusted.
function toPreview(model: models.ImportPreview): ImportPreview {
  return {
    ...model,
    status: importStatuses.find((known) => known === model.status) ?? "refused",
    tunnels: model.tunnels ?? [],
    problems: model.problems ?? [],
  };
}

const identityStates: IdentityState[] = [
  "valid",
  "expired",
  "needs-mfa",
  "needs-sign-in",
  "error",
];

function toIdentityState(state: string): IdentityState {
  return identityStates.find((known) => known === state) ?? "error";
}

function toKind(kind: string): ProfileKind {
  return Object.prototype.hasOwnProperty.call(kindLabels, kind)
    ? (kind as ProfileKind)
    : "none";
}

function toState(state: string): TunnelState {
  return Object.prototype.hasOwnProperty.call(stateLabels, state)
    ? (state as TunnelState)
    : "idle";
}
