import { useState } from "react";
import { messageOf } from "../text";
import type { FolderSource } from "../types";

interface DeckActionsProps {
  /** The decks folder, named when the pointer rests on the button; empty when unknown. */
  folder: string;
  folderSource: FolderSource;
  /** Short labels, for the narrow tunnel list. */
  compact?: boolean;
}

// What a person can do to add deck files: open the decks folder in the system's file
// manager and put a file there. A button waits for its call to end, so a second press
// does not open a second window; why an action failed is said under the buttons.
export function DeckActions({
  folder,
  folderSource,
  compact = false,
}: DeckActionsProps) {
  const [error, setError] = useState("");
  const [opening, setOpening] = useState(false);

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
