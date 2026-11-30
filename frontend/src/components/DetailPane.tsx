import { Fragment, useEffect, useState } from "react";
import { describeProblem, messageOf } from "../text";
import {
  stateLabels,
  type DeckFile,
  type PortSource,
  type ProfileSource,
  type Row,
  type Tunnel,
  type TunnelSource,
  type TunnelState,
} from "../types";
import { CommandHead } from "./CommandHead";
import { IdentityPanel } from "./IdentityPanel";
import { LocalPortPanel } from "./LocalPortPanel";
import { ProfileChooser } from "./ProfileChooser";

interface DetailPaneProps {
  row: Row | null;
  profiles: ProfileSource;
  ports: PortSource;
  tunnels: TunnelSource;
}

// The selected row in detail: where a tunnel goes, or why a deck file cannot be read.
export function DetailPane({ row, profiles, ports, tunnels }: DetailPaneProps) {
  if (row === null) {
    return (
      <p className="detail-hint">
        Select a tunnel in the list to see where it goes.
      </p>
    );
  }
  return row.kind === "tunnel" ? (
    <TunnelDetail
      tunnel={row.tunnel}
      deck={row.deck}
      profiles={profiles}
      ports={ports}
      tunnels={tunnels}
    />
  ) : (
    <BrokenDeck deck={row.deck} />
  );
}

// Where a tunnel goes and what it needs: the state, its one button and its reason on
// top, the route from this computer to the remote end, then the local port and the AWS
// sign-in of its deck file.
function TunnelDetail({
  tunnel,
  deck,
  profiles,
  ports,
  tunnels,
}: {
  tunnel: Tunnel;
  deck: DeckFile;
  profiles: ProfileSource;
  ports: PortSource;
  tunnels: TunnelSource;
}) {
  return (
    <article className="detail" aria-labelledby="detail-title">
      <header className="detail-head">
        <div>
          <h2 id="detail-title" className="detail-title">
            {tunnel.name}
          </h2>
          <p className="detail-sub">
            From the deck <code>{tunnel.deck}</code>
          </p>
        </div>
        <div className="detail-side">
          <StateBadge state={tunnel.state} label={stateLabels[tunnel.state]} />
          <TunnelButton key={tunnel.id} tunnel={tunnel} source={tunnels} />
        </div>
      </header>
      {tunnel.reason && (
        <p
          className={`detail-reason${tunnel.state === "failed" ? " is-failed" : ""}`}
        >
          {tunnel.reason}
        </p>
      )}
      <Route tunnel={tunnel} source={tunnels} />
      <section className="detail-section" aria-labelledby="port-head">
        <CommandHead id="port-head" text="local port" />
        <LocalPortPanel key={tunnel.id} tunnel={tunnel} source={ports} />
      </section>
      <section className="detail-section" aria-labelledby="sign-in-head">
        <CommandHead id="sign-in-head" text="aws sign-in" />
        <ProfileChooser deck={deck} source={profiles} />
        {deck.profile && (
          <IdentityPanel
            profile={deck.profile}
            region={tunnel.region}
            source={profiles}
          />
        )}
      </section>
    </article>
  );
}

// The one button of a tunnel, which follows its state: Connect when nothing runs or after
// a failure, Cancel while it checks, starts or reconnects, Disconnect once it is
// connected. The state itself comes back in the snapshots; the button only waits for
// its call, and a refused call says why under it.
function TunnelButton({
  tunnel,
  source,
}: {
  tunnel: Tunnel;
  source: TunnelSource;
}) {
  const [waiting, setWaiting] = useState(false);
  const [error, setError] = useState("");
  const connects = tunnel.state === "idle" || tunnel.state === "failed";
  const label = connects
    ? "Connect"
    : tunnel.state === "connected"
      ? "Disconnect"
      : "Cancel";

  function press() {
    setError("");
    setWaiting(true);
    (connects ? source.connect(tunnel) : source.disconnect(tunnel))
      .catch((reason: unknown) => setError(messageOf(reason)))
      .finally(() => setWaiting(false));
  }

  return (
    <div className="tunnel-action">
      <button
        type="button"
        className={connects ? "primary" : undefined}
        onClick={press}
        disabled={waiting}
      >
        {label}
      </button>
      {error && (
        <p className="tunnel-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}

// A button that copies text to the clipboard and says so for a moment.
function CopyButton({ text, source }: { text: string; source: TunnelSource }) {
  const [shown, setShown] = useState<"copy" | "copied" | "failed">("copy");

  useEffect(() => {
    if (shown === "copy") {
      return;
    }
    const handle = window.setTimeout(() => setShown("copy"), 1500);
    return () => window.clearTimeout(handle);
  }, [shown]);

  function copy() {
    source
      .copy(text)
      .then(() => setShown("copied"))
      .catch(() => setShown("failed"));
  }

  return (
    <button
      type="button"
      className="copy"
      onClick={copy}
      // The name follows what the button shows, so a screen reader hears "Copied" too.
      aria-label={shown === "copy" ? `Copy ${text}` : undefined}
    >
      {shown === "copied"
        ? "Copied"
        : shown === "failed"
          ? "Copy failed"
          : "Copy"}
    </button>
  );
}

// The way a tunnel goes, hop by hop: the local address on this computer, with a copy
// button, the jump host and, for a tunnel to another host, that host. The nodes and the
// links between them take the color of the tunnel's state.
function Route({ tunnel, source }: { tunnel: Tunnel; source: TunnelSource }) {
  const jumpLabel = tunnel.remoteHost
    ? `jump host, ${tunnel.region}`
    : `jump host, ${tunnel.region}, port ${tunnel.remotePort}`;
  const address = `127.0.0.1:${tunnel.localPort}`;
  return (
    <ol className={`route state-${tunnel.state}`} aria-label="Route">
      <li className="hop">
        <span className="hop-label">this computer</span>
        <span className="hop-address">
          <code className="hop-value">{address}</code>
          <CopyButton text={address} source={source} />
        </span>
      </li>
      <li className="hop">
        <span className="hop-label">{jumpLabel}</span>
        <code className="hop-value">
          <Breakable text={tunnel.jumpHost} />
        </code>
      </li>
      {tunnel.remoteHost && (
        <li className="hop">
          <span className="hop-label">remote host</span>
          <code className="hop-value">
            <Breakable text={`${tunnel.remoteHost}:${tunnel.remotePort}`} />
          </code>
        </li>
      )}
    </ol>
  );
}

// A host name that may wrap after a dot or before a colon, never in the middle of a
// label, when its column is too narrow for it.
function Breakable({ text }: { text: string }) {
  return (
    <>
      {text.split(/(?<=\.)|(?=:)/).map((part, index) => (
        <Fragment key={index}>
          {index > 0 && <wbr />}
          {part}
        </Fragment>
      ))}
    </>
  );
}

function StateBadge({ state, label }: { state: TunnelState; label: string }) {
  return (
    <p className={`badge state-${state}`}>
      <span className={`led state-${state}`} aria-hidden="true" />
      {label}
    </p>
  );
}

// A deck file that cannot be read: its problems, each with its line and field. The Go
// side never puts a value of the file into a problem, so this shows no secret.
function BrokenDeck({ deck }: { deck: DeckFile }) {
  return (
    <article className="detail" aria-labelledby="detail-title">
      <header className="detail-head">
        <div>
          <h2 id="detail-title" className="detail-title">
            {deck.file}
          </h2>
          <p className="detail-sub">Deck file</p>
        </div>
        <StateBadge state="failed" label="Cannot be read" />
      </header>
      <p className="detail-note">
        None of the tunnels of this file are shown until these problems are
        fixed. Fix them in the file and save it; the list updates by itself.
      </p>
      <ul className="problem-list">
        {deck.problems.map((problem, index) => (
          <li key={index}>{describeProblem(problem)}</li>
        ))}
      </ul>
    </article>
  );
}
