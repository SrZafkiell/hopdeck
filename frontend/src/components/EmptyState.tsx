import type { FolderSource, ImportPreview, ImportSource } from "../types";
import { DeckActions } from "./DeckActions";

interface EmptyStateProps {
  /** The decks folder; empty when it is not known, as on the plain dev server. */
  folder: string;
  /** Why the decks folder cannot be read; empty when it can. */
  error: string;
  folderSource: FolderSource;
  importSource: ImportSource;
  onPreview: (preview: ImportPreview) => void;
}

// Shown while no deck file is in the decks folder: what a deck file is and how to add
// one, in two sentences, then where the folder is, with the buttons that import a file
// and open the folder.
export function EmptyState({
  folder,
  error,
  folderSource,
  importSource,
  onPreview,
}: EmptyStateProps) {
  return (
    <div className="empty-state">
      <p className="empty-prompt" aria-hidden="true">
        <span className="sigil">$</span> <span className="cmd">ls decks</span>
        <span className="cursor" />
      </p>
      <h2>No decks here yet</h2>
      <p>
        Hopdeck opens the tunnels described in a deck file, a small file that
        your administrator gives you. Import it or drop it on this window, and
        Hopdeck shows where each tunnel goes before it adds the file to the
        decks folder.
      </p>
      {folder && (
        <p className="empty-folder">
          Decks folder: <code>{folder}</code>
        </p>
      )}
      {error && (
        <p className="empty-error">The decks folder cannot be read: {error}</p>
      )}
      <DeckActions
        folder={folder}
        folderSource={folderSource}
        importSource={importSource}
        onPreview={onPreview}
      />
    </div>
  );
}
