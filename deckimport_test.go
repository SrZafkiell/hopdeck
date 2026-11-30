package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/SrZafkiell/hopdeck/internal/deck"
)

// newDeck is a deck file the decks folder does not hold yet. It suggests example-dev,
// a profile of the fixture's AWS files.
var newDeck = strings.NewReplacer(
	"name: Team databases", "name: New team",
	"profile: team-dev", "profile: example-dev",
).Replace(goodDeck)

// source writes a file to import into a folder of its own, outside the decks folder,
// and returns its path.
func source(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// choosing makes the fixture's file dialog return path.
func (f *fixture) choosing(path string) {
	f.service.chooseFile = func() (string, error) { return path, nil }
}

// folderNames lists the decks folder.
func (f *fixture) folderNames(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(f.service.folder)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestPreviewOfANewDeckFile(t *testing.T) {
	f := newFixture(t)
	f.choosing(source(t, "new.hopdeck.yaml", newDeck))

	preview, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	if preview.Status != importReady || preview.Token == "" || preview.File != "new.hopdeck.yaml" {
		t.Fatalf("preview: %+v", preview)
	}
	if preview.Name != "New team" || preview.SuggestedProfile != "example-dev" || !preview.ProfileFound {
		t.Fatalf("deck and profile: %+v", preview)
	}
	want := []PreviewTunnel{
		{Name: "orders-db", Region: "us-east-1", JumpHost: "i-1234567890abcdef0", RemoteHost: "orders.db.example.internal", RemotePort: 3306, LocalPort: 13306},
		{Name: "web", Region: "us-east-1", JumpHost: "tag:Env=test, tag:Role=jump-host", RemotePort: 8080, LocalPort: 18080},
	}
	if len(preview.Tunnels) != len(want) {
		t.Fatalf("tunnels: %+v", preview.Tunnels)
	}
	for i := range want {
		if preview.Tunnels[i] != want[i] {
			t.Errorf("tunnel %d: %+v, want %+v", i, preview.Tunnels[i], want[i])
		}
	}
	// Nothing is added before the person accepts.
	if names := f.folderNames(t); len(names) != 1 || names[0] != "team.hopdeck.yaml" {
		t.Fatalf("the decks folder changed before accepting: %v", names)
	}
}

func TestPreviewSaysWhenTheProfileIsMissing(t *testing.T) {
	f := newFixture(t)
	f.choosing(source(t, "other.hopdeck.yaml", strings.Replace(goodDeck, "name: Team databases", "name: Other", 1)))
	preview, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	if preview.SuggestedProfile != "team-dev" || preview.ProfileFound {
		t.Fatalf("team-dev is not in the fixture's AWS files: %+v", preview)
	}
}

func TestImportDeckAddsThePreviewedBytes(t *testing.T) {
	f := newFixture(t)
	path := source(t, "new.hopdeck.yaml", newDeck)
	f.choosing(path)
	preview, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	// The file changes on disk after the preview: what is added is what was shown.
	swapped := strings.Replace(newDeck, "orders.db.example.internal", "other.db.example.internal", 1)
	if err := os.WriteFile(path, []byte(swapped), 0o600); err != nil {
		t.Fatal(err)
	}
	emitted := len(f.emitted)

	file, err := f.service.ImportDeck(preview.Token)
	if err != nil {
		t.Fatal(err)
	}
	if file != "new.hopdeck.yaml" {
		t.Fatalf("file %q", file)
	}
	added, err := os.ReadFile(filepath.Join(f.service.folder, file))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(added, []byte(newDeck)) {
		t.Fatalf("the added file is not the previewed one:\n%s", added)
	}
	// No temporary file is left, and the window got a snapshot with the new deck at once.
	if names := f.folderNames(t); len(names) != 2 || names[0] != "new.hopdeck.yaml" || names[1] != "team.hopdeck.yaml" {
		t.Fatalf("decks folder: %v", names)
	}
	if len(f.emitted) == emitted {
		t.Fatal("no snapshot was sent after the import")
	}
	latest := f.emitted[len(f.emitted)-1]
	if len(latest.Decks) != 2 || latest.Decks[0].File != "new.hopdeck.yaml" || len(latest.Decks[0].Tunnels) != 2 {
		t.Fatalf("snapshot: %+v", latest.Decks)
	}

	// A preview is accepted once.
	if _, err := f.service.ImportDeck(preview.Token); err == nil {
		t.Fatal("the same preview was accepted twice")
	}
}

func TestImportDeckTakesOnlyTheLatestPreview(t *testing.T) {
	f := newFixture(t)
	f.choosing(source(t, "first.hopdeck.yaml", newDeck))
	first, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	f.choosing(source(t, "second.hopdeck.yaml", newDeck))
	second, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{first.Token, "", "0123456789abcdef0123456789abcdef"} {
		if _, err := f.service.ImportDeck(token); err == nil || err.Error() != "this preview is out of date; choose the file again" {
			t.Errorf("token %q: %v", token, err)
		}
	}
	if file, err := f.service.ImportDeck(second.Token); err != nil || file != "second.hopdeck.yaml" {
		t.Fatalf("latest preview: %q, %v", file, err)
	}
}

func TestCancelImport(t *testing.T) {
	f := newFixture(t)
	f.choosing(source(t, "new.hopdeck.yaml", newDeck))
	preview, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	f.service.CancelImport()
	if _, err := f.service.ImportDeck(preview.Token); err == nil {
		t.Fatal("a cancelled preview was accepted")
	}
	if names := f.folderNames(t); len(names) != 1 {
		t.Fatalf("decks folder: %v", names)
	}
}

func TestPreviewOfTheSameNameReplaces(t *testing.T) {
	f := newFixture(t)
	if err := f.service.ChooseProfile("team.hopdeck.yaml", "example-dev"); err != nil {
		t.Fatal(err)
	}
	// Another letter case of the same name, as Windows sees names.
	changed := strings.Replace(goodDeck, "local_port: 13306", "local_port: 13307", 1)
	f.choosing(source(t, "TEAM.hopdeck.yaml", changed))
	preview, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	if preview.Status != importReplaces || preview.File != "team.hopdeck.yaml" || preview.Token == "" {
		t.Fatalf("preview: %+v", preview)
	}
	if _, err := f.service.ImportDeck(preview.Token); err != nil {
		t.Fatal(err)
	}
	if names := f.folderNames(t); len(names) != 1 || names[0] != "team.hopdeck.yaml" {
		t.Fatalf("decks folder: %v", names)
	}
	added, err := os.ReadFile(f.deckPath)
	if err != nil || string(added) != changed {
		t.Fatalf("the file was not replaced: %v", err)
	}
	// The choices for the file stay.
	if got := f.savedChoices(t)["team.hopdeck.yaml"]; got != "example-dev" {
		t.Fatalf("profile choice after the replace: %q", got)
	}
}

func TestPreviewOfTheSameFileIsUnchanged(t *testing.T) {
	f := newFixture(t)
	for _, path := range []string{source(t, "team.hopdeck.yaml", goodDeck), f.deckPath} {
		f.choosing(path)
		preview, err := f.service.ChooseDeckToImport()
		if err != nil {
			t.Fatal(err)
		}
		if preview.Status != importUnchanged || preview.Token != "" {
			t.Fatalf("%s: %+v", path, preview)
		}
	}
}

func TestPreviewRefuses(t *testing.T) {
	f := newFixture(t)
	big := goodDeck + "# " + strings.Repeat("x", deck.MaxSize) + "\n"
	secret := "AKIAIOSFODNN7EXAMPLE"
	folder := filepath.Join(t.TempDir(), "folder.hopdeck.yaml")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	missingDir := t.TempDir()

	cases := []struct {
		name, path, reason, problem string
	}{
		// Refused by its name before it is opened: this path does not exist.
		{"not named like a deck file", filepath.Join(missingDir, "notes.txt"), "Only deck files can be imported, and the name of a deck file ends in .hopdeck.yaml.", ""},
		{"a folder", folder, "folder.hopdeck.yaml is a folder, not a deck file.", ""},
		{"missing", filepath.Join(missingDir, "gone.hopdeck.yaml"), "gone.hopdeck.yaml cannot be read: ", ""},
		{"a newer format", source(t, "newer.hopdeck.yaml", "version: 2\n"), "", "format version 2"},
		{"too large", source(t, "big.hopdeck.yaml", big), "", "larger than"},
		{"a credential in it", source(t, "key.hopdeck.yaml", strings.Replace(goodDeck, "host: orders.db.example.internal", "host: "+secret, 1)), "", "looks like an AWS credential"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f.choosing(c.path)
			preview, err := f.service.ChooseDeckToImport()
			if err != nil {
				t.Fatal(err)
			}
			if preview.Status != importRefused || preview.Token != "" || len(preview.Tunnels) != 0 {
				t.Fatalf("preview: %+v", preview)
			}
			if c.reason != "" && !strings.HasPrefix(preview.Reason, c.reason) {
				t.Errorf("reason %q, want it to start with %q", preview.Reason, c.reason)
			}
			if strings.Contains(preview.Reason, missingDir) {
				t.Errorf("the reason names the folder: %q", preview.Reason)
			}
			if c.problem != "" {
				found := false
				for _, problem := range preview.Problems {
					found = found || strings.Contains(problem.Text, c.problem)
					if strings.Contains(problem.Text, secret) {
						t.Errorf("a problem repeats the credential: %q", problem.Text)
					}
				}
				if !found {
					t.Errorf("problems %+v, want one with %q", preview.Problems, c.problem)
				}
			}
		})
	}
	if names := f.folderNames(t); len(names) != 1 {
		t.Fatalf("decks folder: %v", names)
	}
}

func TestChooseDeckToImportClosedOrFailed(t *testing.T) {
	f := newFixture(t)
	f.choosing("")
	preview, err := f.service.ChooseDeckToImport()
	if err != nil || preview.Status != importCancelled || preview.Tunnels == nil || preview.Problems == nil {
		t.Fatalf("closed dialog: %+v, %v", preview, err)
	}

	f.service.chooseFile = func() (string, error) { return "", errors.New("no dialog") }
	if _, err := f.service.ChooseDeckToImport(); err == nil || err.Error() != "the file dialog could not be shown: no dialog" {
		t.Fatalf("failed dialog: %v", err)
	}
}

func TestPreviewDropped(t *testing.T) {
	f := newFixture(t)
	if preview := f.service.previewDropped(nil); preview.Status != importCancelled {
		t.Fatalf("nothing dropped: %+v", preview)
	}
	path := source(t, "new.hopdeck.yaml", newDeck)
	two := f.service.previewDropped([]string{path, path})
	if two.Status != importRefused || two.Reason != "Drop one deck file at a time." {
		t.Fatalf("two files: %+v", two)
	}
	one := f.service.previewDropped([]string{path})
	if one.Status != importReady || one.Token == "" {
		t.Fatalf("one file: %+v", one)
	}
	if _, err := f.service.ImportDeck(one.Token); err != nil {
		t.Fatal(err)
	}
}

func TestImportDeckSaysWhyNot(t *testing.T) {
	f := newFixture(t)
	f.choosing(source(t, "new.hopdeck.yaml", newDeck))
	preview, err := f.service.ChooseDeckToImport()
	if err != nil {
		t.Fatal(err)
	}
	// A file where the decks folder should be: nothing can be added.
	if err := os.RemoveAll(f.service.folder); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(f.service.folder, []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = f.service.ImportDeck(preview.Token)
	if err == nil || !strings.HasPrefix(err.Error(), "the deck file could not be added to the decks folder: ") {
		t.Fatalf("error: %v", err)
	}
}
