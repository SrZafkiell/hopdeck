import { useEffect, useRef, useState } from "react";
import { describeProblem, messageOf } from "../text";
import type { ImportPreview, PreviewTunnel } from "../types";

interface ImportDialogProps {
  preview: ImportPreview;
  /** Adds the previewed file; rejects with the reason when it cannot be added. */
  onAccept: (token: string) => Promise<void>;
  onClose: () => void;
}

// The preview of a deck file before it is added to the decks folder. A deck file decides
// where a person's connections go, so the preview says it in plain words: the profile it
// suggests and, for each tunnel, the port on this computer, the jump host and where it
// ends. Nothing is added until the person presses Import; Cancel has the focus, so Enter
// alone adds nothing. A file that cannot be added says why.
export function ImportDialog({
  preview,
  onAccept,
  onClose,
}: ImportDialogProps) {
  const dialog = useRef<HTMLDialogElement>(null);
  const close = useRef<HTMLButtonElement>(null);
  const [error, setError] = useState("");
  const [adding, setAdding] = useState(false);

  useEffect(() => {
    const element = dialog.current;
    if (element && !element.open) {
      element.showModal();
    }
    // showModal moves the focus to the first button, which would be Import, and React
    // does not write the autofocus attribute it would look for: focus Cancel after it.
    close.current?.focus();
  }, []);

  function accept() {
    setError("");
    setAdding(true);
    onAccept(preview.token).catch((reason: unknown) => {
      setError(messageOf(reason));
      setAdding(false);
    });
  }

  const canAdd = preview.status === "ready" || preview.status === "replaces";
  return (
    <dialog
      ref={dialog}
      className="import-dialog"
      aria-labelledby="import-title"
      onCancel={(event) => {
        // Escape closes it the same way as the Cancel button.
        event.preventDefault();
        onClose();
      }}
    >
      {canAdd ? (
        <AddPreview preview={preview} />
      ) : (
        <Refusal preview={preview} />
      )}
      {error && (
        <p className="import-error" role="alert">
          {error}
        </p>
      )}
      <div className="actions import-actions">
        {canAdd && (
          <button
            type="button"
            className="primary"
            onClick={accept}
            disabled={adding}
          >
            {preview.status === "replaces" ? "Replace" : "Import"}
          </button>
        )}
        <button type="button" onClick={onClose} ref={close}>
          {canAdd ? "Cancel" : "Close"}
        </button>
      </div>
    </dialog>
  );
}

// What adding the file will do: the deck, the profile it suggests and every tunnel.
function AddPreview({ preview }: { preview: ImportPreview }) {
  const count = preview.tunnels.length;
  return (
    <>
      <h2 id="import-title" className="import-title">
        Import {preview.file}?
      </h2>
      <p className="import-sub">
        The deck <code>{preview.name}</code>, with {count} tunnel
        {count === 1 ? "" : "s"}.{" "}
        {preview.suggestedProfile ? (
          <>
            It suggests the AWS profile <code>{preview.suggestedProfile}</code>
            {preview.profileFound
              ? ", which this computer has."
              : ", which this computer does not have; you choose one of yours after importing."}
          </>
        ) : (
          "It suggests no AWS profile; you choose one of yours after importing."
        )}
      </p>
      <table className="import-table">
        <thead>
          <tr>
            <th scope="col">tunnel</th>
            <th scope="col">on this computer</th>
            <th scope="col">through the jump host</th>
            <th scope="col">to</th>
          </tr>
        </thead>
        <tbody>
          {preview.tunnels.map((tunnel) => (
            <tr key={tunnel.name}>
              <th scope="row">{tunnel.name}</th>
              <td>
                <code>127.0.0.1:{tunnel.localPort}</code>
              </td>
              <td>
                <code>{tunnel.jumpHost}</code>
                <span className="import-region">{tunnel.region}</span>
              </td>
              <td>{destination(tunnel)}</td>
            </tr>
          ))}
        </tbody>
      </table>
      {preview.status === "replaces" && (
        <p className="import-note">
          A deck file with this name is already in the decks folder. Importing
          replaces it; your profile and port choices for it stay.
        </p>
      )}
      <p className="import-warning">
        A deck file decides where your connections go. Import it only if you
        know who sent it and these are the hosts you expect.
      </p>
    </>
  );
}

// Why the file is not added: it is already there, or it cannot be.
function Refusal({ preview }: { preview: ImportPreview }) {
  if (preview.status === "unchanged") {
    return (
      <>
        <h2 id="import-title" className="import-title">
          {preview.file} is already in the decks folder
        </h2>
        <p className="import-sub">
          The same file is there, so there is nothing to import.
        </p>
      </>
    );
  }
  return (
    <>
      <h2 id="import-title" className="import-title">
        {preview.file} cannot be imported
      </h2>
      {preview.reason && <p className="import-sub">{preview.reason}</p>}
      {preview.problems.length > 0 && (
        <>
          <p className="import-sub">
            Fix these problems in the file, then import it again:
          </p>
          <ul className="problem-list">
            {preview.problems.map((problem, index) => (
              <li key={index}>{describeProblem(problem)}</li>
            ))}
          </ul>
        </>
      )}
    </>
  );
}

function destination(tunnel: PreviewTunnel) {
  return tunnel.remoteHost ? (
    <code>
      {tunnel.remoteHost}:{tunnel.remotePort}
    </code>
  ) : (
    <>
      port <code>{tunnel.remotePort}</code> on the jump host
    </>
  );
}
