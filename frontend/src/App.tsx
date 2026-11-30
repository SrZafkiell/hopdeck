import { useEffect, useMemo, useState } from "react";
import { DeckActions } from "./components/DeckActions";
import { DetailPane } from "./components/DetailPane";
import { EmptyState } from "./components/EmptyState";
import { ImportDialog } from "./components/ImportDialog";
import { StatusBar } from "./components/StatusBar";
import { TunnelList } from "./components/TunnelList";
import {
  goFolder,
  goImport,
  goPorts,
  goProfiles,
  goTunnels,
  watchDecks,
} from "./decks";
import {
  sampleFolder,
  sampleImport,
  samplePorts,
  sampleProfiles,
  sampleSnapshot,
  sampleTunnels,
} from "./sample";
import {
  emptySnapshot,
  rowsOf,
  type FolderSource,
  type ImportPreview,
  type ImportSource,
  type PortSource,
  type ProfileSource,
  type Snapshot,
  type TunnelSource,
} from "./types";

// In development, ?sample in the address shows a made-up decks folder instead of the
// real one. Production builds drop this branch and the sample data with it.
const usingSample =
  import.meta.env.DEV &&
  new URLSearchParams(window.location.search).has("sample");

function App() {
  const [snapshot, setSnapshot] = useState<Snapshot>(
    usingSample ? sampleSnapshot : emptySnapshot,
  );
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [noticeDismissed, setNoticeDismissed] = useState(false);
  // The preview shown for import, and the deck file to select once it is in the list.
  const [preview, setPreview] = useState<ImportPreview | null>(null);
  const [selectFile, setSelectFile] = useState<string | null>(null);
  const profiles = useMemo<ProfileSource>(
    () => (usingSample ? sampleProfiles(setSnapshot) : goProfiles),
    [],
  );
  const ports = useMemo<PortSource>(
    () => (usingSample ? samplePorts(setSnapshot) : goPorts),
    [],
  );
  const imports = useMemo<ImportSource>(
    () => (usingSample ? sampleImport(setSnapshot) : goImport),
    [],
  );
  const tunnels = useMemo<TunnelSource>(
    () => (usingSample ? sampleTunnels(setSnapshot) : goTunnels),
    [],
  );
  const folder: FolderSource = usingSample ? sampleFolder : goFolder;

  useEffect(() => {
    if (usingSample) {
      return;
    }
    return watchDecks(setSnapshot);
  }, []);

  // A file dropped on the window is previewed like a chosen one.
  useEffect(
    () =>
      imports.onDrop((dropped) => {
        if (dropped.status !== "cancelled") {
          setPreview(dropped);
        }
      }),
    [imports],
  );

  const rows = rowsOf(snapshot);
  const selected = rows.find((row) => row.id === selectedId) ?? null;
  const tunnelCount = rows.filter((row) => row.kind === "tunnel").length;

  // After an import, the first row of the added file is selected as soon as it is in
  // the list, so the person sees what was added.
  useEffect(() => {
    if (selectFile === null) {
      return;
    }
    const added = rows.find((row) => row.deck.file === selectFile);
    if (added) {
      setSelectedId(added.id);
      setSelectFile(null);
    }
  }, [rows, selectFile]);

  async function acceptImport(token: string) {
    const file = await imports.accept(token);
    setPreview(null);
    setSelectFile(file);
  }

  function closeImport() {
    setPreview(null);
    // Nothing to tell when this fails: the preview simply stays unused.
    imports.cancel().catch(() => {});
  }

  return (
    <div className="app" data-file-drop-target>
      {snapshot.notice && !noticeDismissed && (
        <div className="notice" role="status">
          <span>{snapshot.notice}</span>
          <button type="button" onClick={() => setNoticeDismissed(true)}>
            Dismiss
          </button>
        </div>
      )}
      <div className="panes">
        <nav className="pane list-pane" aria-label="Tunnel list">
          <div className="cmd-head pane-head" aria-hidden="true">
            <span className="sigil">$</span>
            <span className="cmd">ls tunnels</span>
            <span className="rule" />
            <span className="meta">{tunnelCount}</span>
          </div>
          <div className="list-scroll">
            <TunnelList
              rows={rows}
              selectedId={selectedId}
              onSelect={setSelectedId}
            />
          </div>
          {rows.length > 0 && (
            <div className="list-foot">
              <DeckActions
                folder={snapshot.folder}
                folderSource={folder}
                importSource={imports}
                onPreview={setPreview}
                compact
              />
            </div>
          )}
        </nav>
        <main className="pane detail-pane">
          {rows.length === 0 ? (
            <EmptyState
              folder={snapshot.folder}
              error={snapshot.error}
              folderSource={folder}
              importSource={imports}
              onPreview={setPreview}
            />
          ) : (
            <DetailPane
              row={selected}
              profiles={profiles}
              ports={ports}
              tunnels={tunnels}
            />
          )}
        </main>
      </div>
      <StatusBar snapshot={snapshot} />
      {preview && (
        <ImportDialog
          key={preview.token || `${preview.status}:${preview.file}`}
          preview={preview}
          onAccept={acceptImport}
          onClose={closeImport}
        />
      )}
    </div>
  );
}

export default App;
