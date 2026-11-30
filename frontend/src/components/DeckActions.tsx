import { useState } from "react";
import { messageOf } from "../text";
import type { FolderSource, ImportPreview, ImportSource } from "../types";

interface DeckActionsProps {
  /** The decks folder, named when the pointer rests on its button; empty when unknown. */
  folder: string;
  folderSource: FolderSource;
  importSource: ImportSource;
  /** Shows the preview of a file chosen to import. */
  onPreview: (preview: ImportPreview) => void;
  /** Short labels, for the narrow tunnel list. */
  compact?: boolean;
}

// What a person can do to add deck files: import one, which shows a preview first, or
// open the decks folder in the system's file manager and put it there. A button waits
// for its call to end, so a second press does not open a second dialog or window; why
// an action failed is said under the buttons.
export function DeckActions({
  folder,
  folderSource,
  importSource,
  onPreview,
  compact = false,
}: DeckActionsProps) {
  const [error, setError] = useState("");
  const [choosing, setChoosing] = useState(false);
  const [opening, setOpening] = useState(false);

  function importDeck() {
    setError("");
    setChoosing(true);
    importSource
      .choose()
      .then((preview) => {
        if (preview.status !== "cancelled") {
          onPreview(preview);
        }
      })
      .catch((reason: unknown) => setError(messageOf(reason)))
      .finally(() => setChoosing(false));
  }

  function openFolder() {
    setError("");
    setOpening(true);
    folderSource
      .open()
      .catch((reason: unknown) => setError(messageOf(reason)))
      .finally(() => setOpening(false));
  }

  return (
    <div className="deck-actions">
      <div className="actions">
        <button
          type="button"
          className="primary"
          onClick={importDeck}
          disabled={choosing}
        >
          {compact ? "Import deck" : "Import a deck file"}
        </button>
        <button
          type="button"
          onClick={openFolder}
          disabled={opening}
          title={folder || undefined}
        >
          {compact ? "Open folder" : "Open the decks folder"}
        </button>
      </div>
      {error && (
        <p className="deck-error" role="alert">
          {error}
        </p>
      )}
    </div>
  );
}
