import {
  isRunning,
  maxLocalPort,
  minLocalPort,
  type DeckFile,
  type FolderSource,
  type ImportPreview,
  type ImportSource,
  type PortSource,
  type ProfileOption,
  type ProfileSource,
  type Snapshot,
  type Tunnel,
  type TunnelSource,
  type TunnelState,
} from "./types";

// A made-up decks folder for development previews: open the dev server with ?sample in
// the address to see it. Every value is an example (the documented AWS example instance
// ID, .example.internal host names), and production builds leave this data out because
// only a development-only branch of App uses it.
export const sampleSnapshot: Snapshot = {
  folder: "C:\\Users\\example\\AppData\\Roaming\\Hopdeck\\decks",
  error: "",
  notice: "",
  decks: [
    {
      file: "old-team.hopdeck.yaml",
      name: "old-team.hopdeck.yaml",
      profile: "",
      suggestedProfile: "",
      problems: [
        {
          line: 1,
          field: "version",
          text: "the file uses format version 2 and this Hopdeck reads up to version 1; update Hopdeck to open it",
        },
      ],
      tunnels: [],
    },
    {
      file: "staging.hopdeck.yaml",
      name: "staging",
      profile: "",
      suggestedProfile: "example-admin",
      problems: [],
      tunnels: [
        {
          id: "staging.hopdeck.yaml/admin-api",
          name: "admin-api",
          deck: "staging",
          deckFile: "staging.hopdeck.yaml",
          region: "eu-west-1",
          jumpHost: "tag:Name=staging-jump",
          remoteHost: "admin.api.example.internal",
          remotePort: 8443,
          localPort: 18443,
          deckPort: 18443,
          profile: null,
          state: "failed",
          reason: "No AWS profile is chosen for this deck file yet.",
        },
      ],
    },
    {
      file: "team-databases.hopdeck.yaml",
      name: "team-databases",
      profile: "example-dev",
      suggestedProfile: "example-dev",
      problems: [],
      tunnels: [
        {
          id: "team-databases.hopdeck.yaml/orders-db",
          name: "orders-db",
          deck: "team-databases",
          deckFile: "team-databases.hopdeck.yaml",
          region: "us-east-1",
          jumpHost: "i-1234567890abcdef0",
          remoteHost: "orders.db.example.internal",
          remotePort: 3306,
          localPort: 13306,
          deckPort: 13306,
          profile: "example-dev",
          state: "connected",
          reason: "",
        },
        {
          id: "team-databases.hopdeck.yaml/reports-db",
          name: "reports-db",
          deck: "team-databases",
          deckFile: "team-databases.hopdeck.yaml",
          region: "us-east-1",
          jumpHost: "tag:Role=jump-host",
          remoteHost: "reports.db.example.internal",
          remotePort: 5432,
          localPort: 15432,
          deckPort: 15432,
          profile: "example-dev",
          state: "idle",
          reason: "",
        },
      ],
    },
  ],
};

// Made-up AWS profiles for the sample.
const sampleProfileOptions: ProfileOption[] = [
  { name: "example-admin", kind: "role" },
  { name: "example-dev", kind: "keys" },
  { name: "example-sso", kind: "identity-center" },
];

// A profile source for the sample: it lists the made-up profiles and applies a choice
// to the sample snapshot, as the Go side would after saving it.
export function sampleProfiles(
  apply: (change: (snapshot: Snapshot) => Snapshot) => void,
): ProfileSource {
  return {
    async list() {
      return { profiles: sampleProfileOptions, error: "" };
    },
    async check(profile) {
      const none = { account: "", caller: "" };
      switch (profile) {
        case "example-dev":
          return {
            state: "valid",
            account: "123456789012",
            caller: "arn:aws:iam::123456789012:user/example-user",
            reason: "",
          };
        case "example-admin":
          return {
            state: "needs-mfa",
            ...none,
            reason: "This profile asks for an MFA code before it can be used.",
          };
        case "example-sso":
          return {
            state: "needs-sign-in",
            ...none,
            reason:
              "The IAM Identity Center sign-in of this profile has expired or has not happened yet.",
          };
        default:
          return {
            state: "error",
            ...none,
            reason: `The profile ${profile} is not in your AWS configuration files.`,
          };
      }
    },
    async choose(deckFile, profile) {
      apply((snapshot) => ({
        ...snapshot,
        decks: snapshot.decks.map((deck) =>
          deck.file !== deckFile
            ? deck
            : {
                ...deck,
                profile,
                tunnels: deck.tunnels.map((tunnel): Tunnel => ({
                  ...tunnel,
                  profile: profile || null,
                  state: "idle",
                  reason: profile
                    ? ""
                    : "No AWS profile is chosen for this deck file yet.",
                })),
              },
        ),
      }));
    },
  };
}

// Made-up files to import, in the order the sample's import button previews them: a new
// deck file, one that replaces a deck file of the sample, one with a problem in it and
// one that is not named like a deck file.
const samplePreviews: ImportPreview[] = [
  {
    status: "ready",
    token: "sample-platform",
    file: "platform.hopdeck.yaml",
    name: "platform",
    suggestedProfile: "example-sso",
    profileFound: true,
    tunnels: [
      {
        name: "grafana",
        region: "eu-west-1",
        jumpHost: "tag:Name=platform-jump",
        remoteHost: "grafana.platform.example.internal",
        remotePort: 3000,
        localPort: 13000,
      },
      {
        name: "jump-ssh",
        region: "eu-west-1",
        jumpHost: "i-1234567890abcdef0",
        remoteHost: "",
        remotePort: 22,
        localPort: 12222,
      },
    ],
    reason: "",
    problems: [],
  },
  {
    status: "replaces",
    token: "sample-staging",
    file: "staging.hopdeck.yaml",
    name: "staging",
    suggestedProfile: "team-admin",
    profileFound: false,
    tunnels: [
      {
        name: "admin-api",
        region: "eu-west-1",
        jumpHost: "tag:Name=staging-jump",
        remoteHost: "admin.api.example.internal",
        remotePort: 9443,
        localPort: 18443,
      },
    ],
    reason: "",
    problems: [],
  },
  {
    status: "refused",
    token: "",
    file: "vendor.hopdeck.yaml",
    name: "",
    suggestedProfile: "",
    profileFound: false,
    tunnels: [],
    reason: "",
    problems: [
      {
        line: 9,
        field: "tunnels[1].remote.host",
        text: "looks like an AWS credential; a deck file never holds one, so remove it and share credentials another way",
      },
    ],
  },
  {
    status: "refused",
    token: "",
    file: "notes.txt",
    name: "",
    suggestedProfile: "",
    profileFound: false,
    tunnels: [],
    reason:
      "Only deck files can be imported, and the name of a deck file ends in .hopdeck.yaml.",
    problems: [],
  },
];

// The deck file a sample preview adds, as the Go side would load it.
function deckOf(preview: ImportPreview, profile: string): DeckFile {
  return {
    file: preview.file,
    name: preview.name,
    profile,
    suggestedProfile: preview.suggestedProfile,
    problems: [],
    tunnels: preview.tunnels.map((tunnel): Tunnel => ({
      ...tunnel,
      id: `${preview.file}/${tunnel.name}`,
      deck: preview.name,
      deckFile: preview.file,
      deckPort: tunnel.localPort,
      profile: profile || null,
      state: "idle",
      reason: profile ? "" : "No AWS profile is chosen for this deck file yet.",
    })),
  };
}

// An import source for the sample: each press of the import button previews the next
// made-up file, and accepting adds it to the sample snapshot (in place of a deck file of
// the same name, whose profile stays). Nothing is dropped on the dev server.
export function sampleImport(
  apply: (change: (snapshot: Snapshot) => Snapshot) => void,
): ImportSource {
  let turn = 0;
  return {
    async choose() {
      const preview = samplePreviews[turn % samplePreviews.length];
      turn += 1;
      return preview;
    },
    async accept(token) {
      const preview = samplePreviews.find(
        (each) => token !== "" && each.token === token,
      );
      if (!preview) {
        throw new Error("this preview is out of date; choose the file again");
      }
      apply((snapshot) => {
        const old = snapshot.decks.find((deck) => deck.file === preview.file);
        const added = deckOf(preview, old?.profile ?? "");
        const decks = old
          ? snapshot.decks.map((deck) => (deck === old ? added : deck))
          : [...snapshot.decks, added].sort((a, b) =>
              a.file.localeCompare(b.file),
            );
        return { ...snapshot, decks };
      });
      return preview.file;
    },
    async cancel() {},
    onDrop() {
      return () => {};
    },
  };
}

// A tunnel source for the sample. Connect walks a tunnel through checking and starting to
// connected in about a second, with the Go side's reasons; a tunnel without a profile, or
// on the sample's busy port 15432, fails at the check instead. Nothing listens anywhere,
// and copying is left to the real window.
export function sampleTunnels(
  apply: (change: (snapshot: Snapshot) => Snapshot) => void,
): TunnelSource {
  const timers = new Map<string, number[]>();
  const set = (id: string, state: TunnelState, reason: string) =>
    apply((snapshot) => ({
      ...snapshot,
      decks: snapshot.decks.map((deck) => ({
        ...deck,
        tunnels: deck.tunnels.map((each) =>
          each.id === id ? { ...each, state, reason } : each,
        ),
      })),
    }));
  const later = (id: string, delay: number, step: () => void) => {
    timers.set(id, [...(timers.get(id) ?? []), window.setTimeout(step, delay)]);
  };
  const stop = (id: string) => {
    for (const handle of timers.get(id) ?? []) {
      window.clearTimeout(handle);
    }
    timers.delete(id);
  };
  return {
    async connect(tunnel) {
      if (isRunning(tunnel.state)) {
        throw new Error(`the tunnel ${tunnel.name} is already ${tunnel.state}`);
      }
      stop(tunnel.id);
      set(
        tunnel.id,
        "checking",
        "Checking the local port and the AWS credentials.",
      );
      later(tunnel.id, 450, () => {
        if (!tunnel.profile) {
          set(
            tunnel.id,
            "failed",
            "No AWS profile is chosen for this deck file yet.",
          );
          return;
        }
        if (tunnel.localPort === 15432) {
          set(
            tunnel.id,
            "failed",
            "Port 15432 on this computer is already in use by another program. Pick another port for this tunnel, or close that program.",
          );
          return;
        }
        set(
          tunnel.id,
          "starting",
          "Opening a Session Manager session through the jump host.",
        );
        later(tunnel.id, 650, () =>
          set(
            tunnel.id,
            "connected",
            "Traffic to the local address goes through the jump host.",
          ),
        );
      });
    },
    async disconnect(tunnel) {
      if (!isRunning(tunnel.state)) {
        throw new Error(`the tunnel ${tunnel.name} is not running`);
      }
      stop(tunnel.id);
      set(
        tunnel.id,
        "idle",
        tunnel.state === "connected"
          ? "Disconnected. Connect to open it again."
          : "Stopped before the session opened.",
      );
    },
    async copy() {},
  };
}

// A folder source for the sample: the dev server has no file manager to open, so the
// sample takes the time a file manager takes to start, and nothing more.
export const sampleFolder: FolderSource = {
  async open() {
    await new Promise((done) => setTimeout(done, 400));
  },
};

// A port source for the sample. On the made-up computer, port 15432 is busy with 15433
// suggested, the ports 49152 to 49251 are kept by the system, and every other port is
// free. A picked port is applied to the sample snapshot, as the Go side would after
// saving it.
export function samplePorts(
  apply: (change: (snapshot: Snapshot) => Snapshot) => void,
): PortSource {
  return {
    async check(tunnel) {
      const port = tunnel.localPort;
      if (port === 15432) {
        return {
          port,
          free: false,
          reason:
            "Port 15432 on this computer is already in use by another program. Pick another port for this tunnel, or close that program.",
          suggestion: 15433,
        };
      }
      if (port >= 49152 && port <= 49251) {
        return {
          port,
          free: false,
          reason: `This computer does not allow listening on port ${port}. On Windows that usually means the port is in a range the system keeps for itself, for example for Hyper-V. Pick another port for this tunnel.`,
          suggestion: 0,
        };
      }
      return { port, free: true, reason: "", suggestion: 0 };
    },
    async choose(tunnel, port) {
      if (port !== 0 && (port < minLocalPort || port > maxLocalPort)) {
        throw new Error(
          `the local port must be between ${minLocalPort} and ${maxLocalPort}`,
        );
      }
      apply((snapshot) => ({
        ...snapshot,
        decks: snapshot.decks.map((deck) => ({
          ...deck,
          tunnels: deck.tunnels.map((each): Tunnel =>
            each.id !== tunnel.id
              ? each
              : { ...each, localPort: port === 0 ? each.deckPort : port },
          ),
        })),
      }));
    },
  };
}
