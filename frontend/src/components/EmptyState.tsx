import type { FolderSource } from "../types";
import { DeckActions } from "./DeckActions";

interface EmptyStateProps {
  /** The decks folder; empty when it is not known, as on the plain dev server. */
  folder: string;
  /** Why the decks folder cannot be read; empty when it can. */
  error: string;
  folderSource: FolderSource;
}

// Shown while no deck file is in the decks folder: what a deck file is and how to add
// one, in two sentences, then where the folder is, with a button that opens it.
export function EmptyState({ folder, error, folderSource }: EmptyStateProps) {
  return (
    <div className="empty-state">
      <p className="empty-prompt" aria-hidden="true">
        <span className="sigil">$</span> <span className="cmd">ls decks</span>
        <span className="cursor" />
      </p>
      <h2>No deck files yet</h2>
      <p>
        Hopdeck opens the tunnels described in a deck file, a small file that
        your administrator gives you. Put the deck file in the decks folder and
        its tunnels appear in the list.
      </p>
      {folder && (
        <p className="empty-folder">
          Decks folder: <code>{folder}</code>
        </p>
      )}
      {error && (
        <p className="empty-error">The decks folder cannot be read: {error}</p>
      )}
      <DeckActions folder={folder} folderSource={folderSource} />
    </div>
  );
}
