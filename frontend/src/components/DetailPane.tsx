import { Fragment } from "react";
import {
  stateLabels,
  type DeckFile,
  type PortSource,
  type Problem,
  type ProfileSource,
  type Row,
  type Tunnel,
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
}

// The selected row in detail: where a tunnel goes, or why a deck file cannot be read.
export function DetailPane({ row, profiles, ports }: DetailPaneProps) {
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
    />
  ) : (
    <BrokenDeck deck={row.deck} />
  );
}

// Where a tunnel goes and what it needs: the state and its reason on top, the route from
// this computer to the remote end, then the local port and the AWS sign-in of its deck
// file.
function TunnelDetail({
  tunnel,
  deck,
  profiles,
  ports,
}: {
  tunnel: Tunnel;
  deck: DeckFile;
  profiles: ProfileSource;
  ports: PortSource;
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
        <StateBadge state={tunnel.state} label={stateLabels[tunnel.state]} />
      </header>
      {tunnel.reason && (
        <p
          className={`detail-reason${tunnel.state === "failed" ? " is-failed" : ""}`}
        >
          {tunnel.reason}
        </p>
      )}
      <Route tunnel={tunnel} />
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

// The way a tunnel goes, hop by hop: the local address on this computer, the jump host
// and, for a tunnel to another host, that host. The nodes and the links between them
// take the color of the tunnel's state.
function Route({ tunnel }: { tunnel: Tunnel }) {
  const jumpLabel = tunnel.remoteHost
    ? `jump host, ${tunnel.region}`
    : `jump host, ${tunnel.region}, port ${tunnel.remotePort}`;
  return (
    <ol className={`route state-${tunnel.state}`} aria-label="Route">
      <li className="hop">
        <span className="hop-label">this computer</span>
        <code className="hop-value">127.0.0.1:{tunnel.localPort}</code>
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

function describeProblem(problem: Problem): string {
  const where = [problem.line > 0 ? `Line ${problem.line}` : "", problem.field]
    .filter(Boolean)
    .join(", ");
  const text = problem.text.charAt(0).toUpperCase() + problem.text.slice(1);
  return where ? `${where}: ${problem.text}` : text;
}
