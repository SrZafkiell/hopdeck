package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/SrZafkiell/hopdeck/internal/deck"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// eventImportPreview carries the preview of a deck file dropped on the window.
const eventImportPreview = "import-preview"

func init() {
	application.RegisterEvent[ImportPreview](eventImportPreview)
}

// The states of an import preview.
const (
	// importReady: the file can be added to the decks folder.
	importReady = "ready"
	// importReplaces: the file can be added in place of a different file of the same name.
	importReplaces = "replaces"
	// importUnchanged: the same file is already in the decks folder.
	importUnchanged = "unchanged"
	// importRefused: the file cannot be added; Reason or Problems say why.
	importRefused = "refused"
	// importCancelled: no file was chosen.
	importCancelled = "cancelled"
)

// ImportPreview is what the window shows of a deck file before it is added to the decks
// folder: what it will do, in plain words, or why it cannot be added. A deck file comes
// from someone else, so this preview is the control until signed deck files (M07): the
// person sees where each tunnel ends before anything is copied.
type ImportPreview struct {
	// Status is ready, replaces, unchanged, refused or cancelled.
	Status string `json:"status"`
	// Token names this preview in ImportDeck; empty unless the file can be added.
	Token string `json:"token"`
	// File is the name the file has, and keeps, in the decks folder.
	File string `json:"file"`
	// Name is the deck's name inside the file.
	Name string `json:"name"`
	// SuggestedProfile is the AWS profile the file suggests; empty when it suggests none.
	SuggestedProfile string `json:"suggestedProfile"`
	// ProfileFound is true when this computer has a profile of that name.
	ProfileFound bool            `json:"profileFound"`
	Tunnels      []PreviewTunnel `json:"tunnels"`
	// Reason says why a file is refused when the cause is not inside it, such as its
	// name; Problems list what is wrong inside it.
	Reason   string        `json:"reason"`
	Problems []ProblemView `json:"problems"`
}

// PreviewTunnel is one tunnel of a deck file as the file describes it.
type PreviewTunnel struct {
	Name       string `json:"name"`
	Region     string `json:"region"`
	JumpHost   string `json:"jumpHost"`
	RemoteHost string `json:"remoteHost"`
	RemotePort int    `json:"remotePort"`
	LocalPort  int    `json:"localPort"`
}

// pendingImport is a previewed file that ImportDeck may add: the bytes read for the
// preview, so what is added is exactly what the person saw.
type pendingImport struct {
	token string
	file  string
	data  []byte
}

// importer holds the one preview that may be accepted. A new preview replaces it.
type importer struct {
	mu      sync.Mutex
	pending *pendingImport
}

// ChooseDeckToImport shows the system's file dialog and previews the deck file chosen
// there. The dialog runs on the Go side, so the window never hands Hopdeck a path.
func (s *DeckService) ChooseDeckToImport() (ImportPreview, error) {
	path, err := s.chooseFile()
	if err != nil {
		return ImportPreview{}, fmt.Errorf("the file dialog could not be shown: %w", err)
	}
	if path == "" {
		return emptyPreview(importCancelled, ""), nil
	}
	return s.preview(path), nil
}

// ImportDeck adds the previewed deck file to the decks folder, from the bytes that were
// read for the preview. It writes a hidden temporary file first and renames it, so the
// folder never holds half a deck file. Only the latest preview can be accepted.
func (s *DeckService) ImportDeck(token string) (string, error) {
	s.imports.mu.Lock()
	pending := s.imports.pending
	if pending == nil || token == "" || token != pending.token {
		s.imports.mu.Unlock()
		return "", errors.New("this preview is out of date; choose the file again")
	}
	s.imports.pending = nil
	s.imports.mu.Unlock()

	if err := writeDeckFile(s.folder, pending.file, pending.data); err != nil {
		return "", fmt.Errorf("the deck file could not be added to the decks folder: %w", err)
	}
	// The window sees the new file at once instead of at the next look at the folder.
	s.update(deck.ReadFolder(s.folder))
	return pending.file, nil
}

// CancelImport drops the preview the window was showing.
func (s *DeckService) CancelImport() {
	s.imports.mu.Lock()
	s.imports.pending = nil
	s.imports.mu.Unlock()
}

// previewDropped previews a file dropped on the window. It is not a window call: main
// calls it from the window's drop event. The page can also report a drop, so the paths
// are not trusted: only a file named like a deck file is read, its values reach the
// window only as the preview of a deck file, and nothing is added until the person
// accepts.
func (s *DeckService) previewDropped(paths []string) ImportPreview {
	switch len(paths) {
	case 0:
		return emptyPreview(importCancelled, "")
	case 1:
		return s.preview(paths[0])
	default:
		preview := emptyPreview(importRefused, "")
		preview.Reason = "Drop one deck file at a time."
		return preview
	}
}

// preview reads and checks one deck file and keeps it as the preview that may be
// accepted. A file that is not named like a deck file is refused before it is read.
func (s *DeckService) preview(path string) ImportPreview {
	name := filepath.Base(path)
	refused := func(reason string) ImportPreview {
		preview := emptyPreview(importRefused, name)
		preview.Reason = reason
		return preview
	}
	if !deck.IsDeckFile(name) {
		return refused(fmt.Sprintf("Only deck files can be imported, and the name of a deck file ends in %s.", deck.Suffix))
	}
	data, err := readDeckFile(path)
	if err != nil {
		return refused(err.Error())
	}
	parsed, err := deck.Parse(name, data)
	if err != nil {
		preview := emptyPreview(importRefused, name)
		preview.Problems = problemsOf(err)
		return preview
	}

	preview := emptyPreview(importReady, name)
	if existing, found := s.sameName(name); found {
		preview.File = existing
		preview.Status = importReplaces
		// #nosec G304 -- a name from the decks folder's own listing, read inside that folder
		if current, err := os.ReadFile(filepath.Join(s.folder, existing)); err == nil && bytes.Equal(current, data) {
			preview.Status = importUnchanged
		}
	}
	preview.Name = parsed.Name
	preview.SuggestedProfile = parsed.Profile
	if parsed.Profile != "" {
		known, _ := s.knownProfiles()
		preview.ProfileFound = known[parsed.Profile]
	}
	for _, tunnel := range parsed.Tunnels {
		preview.Tunnels = append(preview.Tunnels, PreviewTunnel{
			Name:       tunnel.Name,
			Region:     tunnel.Region,
			JumpHost:   jumpHostText(tunnel.JumpHost),
			RemoteHost: tunnel.Remote.Host,
			RemotePort: tunnel.Remote.Port,
			LocalPort:  tunnel.LocalPort,
		})
	}

	s.imports.mu.Lock()
	defer s.imports.mu.Unlock()
	s.imports.pending = nil
	if preview.Status == importUnchanged {
		return preview
	}
	preview.Token = newToken()
	s.imports.pending = &pendingImport{token: preview.Token, file: preview.File, data: data}
	return preview
}

// sameName finds a file of the decks folder whose name is the given one in any letter
// case, as Windows sees names, so an import replaces it instead of adding a near twin.
func (s *DeckService) sameName(name string) (string, bool) {
	entries, err := os.ReadDir(s.folder)
	if err != nil {
		return "", false
	}
	for _, entry := range entries {
		if strings.EqualFold(entry.Name(), name) && !entry.IsDir() {
			return entry.Name(), true
		}
	}
	return "", false
}

// readDeckFile reads a file to import, refusing what cannot be a deck file before
// reading it: a folder, a device or a pipe. It reads at most one byte more than
// deck.MaxSize, so the parser refuses a huge file without it being read whole.
func readDeckFile(path string) ([]byte, error) {
	name := filepath.Base(path)
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", name, causeOf(err))
	}
	if info.IsDir() {
		return nil, fmt.Errorf("%s is a folder, not a deck file.", name)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file.", name)
	}
	// #nosec G304 -- the file the person chose to import, checked to be a regular file first
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", name, causeOf(err))
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, deck.MaxSize+1))
	if err != nil {
		return nil, fmt.Errorf("%s cannot be read: %w", name, err)
	}
	return data, nil
}

// causeOf is the system's reason inside a path error, without the full path, which the
// window does not need: the file's name is said already.
func causeOf(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

// writeDeckFile puts data into the decks folder under name: into a hidden temporary file
// first, which the folder's reader ignores, then renamed into place.
func writeDeckFile(folder, name string, data []byte) error {
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	temp, err := os.CreateTemp(folder, ".import-*.tmp")
	if err != nil {
		return err
	}
	tempName := temp.Name()
	defer os.Remove(tempName) // Fails harmlessly once the file is renamed.
	if _, err := temp.Write(data); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(tempName, filepath.Join(folder, name))
}

// emptyPreview is a preview with its lists set, so the window never gets null for them.
func emptyPreview(status, file string) ImportPreview {
	return ImportPreview{Status: status, File: file, Tunnels: []PreviewTunnel{}, Problems: []ProblemView{}}
}

// newToken returns 16 random bytes as hex, to name one preview.
func newToken() string {
	buffer := make([]byte, 16)
	if _, err := rand.Read(buffer); err != nil {
		// crypto/rand does not fail on the supported systems; without randomness no
		// preview can be accepted, which is the safe way to fail.
		return ""
	}
	return hex.EncodeToString(buffer)
}

// chooseDeckFile shows the system's open-file dialog for one deck file, over the
// window when there is one. An empty path means the person closed it.
func chooseDeckFile() (string, error) {
	app := application.Get()
	if app == nil {
		return "", errors.New("the application is not running")
	}
	dialog := app.Dialog.OpenFile().
		SetTitle("Import a deck file").
		CanChooseFiles(true).
		CanChooseDirectories(false).
		AddFilter("Deck files (*"+deck.Suffix+")", "*"+deck.Suffix).
		AddFilter("All files", "*.*")
	if window := app.Window.Current(); window != nil {
		dialog = dialog.AttachToWindow(window)
	}
	return dialog.PromptForSingleSelection()
}
