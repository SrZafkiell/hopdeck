package main

import (
	"embed"
	"log"

	"github.com/SrZafkiell/hopdeck/internal/appdir"
	"github.com/SrZafkiell/hopdeck/internal/profiles"
	"github.com/SrZafkiell/hopdeck/internal/settings"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// The built front end is embedded, so the executable needs no files next to it.
//
//go:embed all:frontend/dist
var assets embed.FS

func main() {
	folder, err := appdir.Decks()
	if err != nil {
		log.Fatalf("the decks folder cannot be created: %v", err)
	}
	settingsPath, err := appdir.SettingsFile()
	if err != nil {
		log.Fatalf("the settings file cannot be located: %v", err)
	}
	store := settings.NewStore(settingsPath)
	current, notice := store.Load()
	// Writing the settings back creates the file on the first start and keeps it in the
	// current schema version. A store that could not read the file refuses to write.
	if err := store.Save(current); err != nil {
		log.Printf("settings not saved: %v", err)
	}
	profileFiles, err := profiles.DefaultFiles()
	if err != nil {
		// Without a home folder there are no AWS files to read; the chooser then says so.
		log.Printf("the AWS configuration files cannot be located: %v", err)
	}
	decks := NewDeckService(DeckServiceOptions{
		Folder:       folder,
		Notice:       notice,
		Store:        store,
		Settings:     current,
		ProfileFiles: profileFiles,
	})

	app := application.New(application.Options{
		Name:        "Hopdeck",
		Description: "AWS Session Manager tunnels from a shared deck file",
		Services: []application.Service{
			application.NewService(decks),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})
	// Set before Run, so before the service starts watching and can emit.
	decks.emit = func(snapshot Snapshot) {
		app.Event.Emit(eventDecks, snapshot)
	}

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:     "Hopdeck",
		Width:     1000,
		Height:    640,
		MinWidth:  760,
		MinHeight: 480,
		URL:       "/",
		// A deck file dropped on the window is previewed for import; the page marks the
		// area that takes a drop with data-file-drop-target.
		EnableFileDrop: true,
		// The window's own colors come from the palette of frontend/src/styles.css, so
		// it never flashes white while the page loads and the title bar matches it.
		BackgroundColour: application.NewRGB(0x07, 0x06, 0x0c),
		Windows: application.WindowsWindow{
			Theme: application.Dark,
			CustomTheme: application.ThemeSettings{
				DarkModeActive: &application.WindowTheme{
					TitleBarColour:  application.NewRGBPtr(0x14, 0x10, 0x1f),
					TitleTextColour: application.NewRGBPtr(0xec, 0xe7, 0xf6),
					BorderColour:    application.NewRGBPtr(0x2a, 0x21, 0x40),
				},
				DarkModeInactive: &application.WindowTheme{
					TitleBarColour:  application.NewRGBPtr(0x0d, 0x0a, 0x16),
					TitleTextColour: application.NewRGBPtr(0x89, 0x7b, 0xa6),
					BorderColour:    application.NewRGBPtr(0x1f, 0x18, 0x34),
				},
			},
		},
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		app.Event.Emit(eventImportPreview, decks.previewDropped(event.Context().DroppedFiles()))
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
