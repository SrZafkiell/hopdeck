package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SrZafkiell/hopdeck/internal/awsapi/awssdk"
	"github.com/SrZafkiell/hopdeck/internal/deck"
	"github.com/SrZafkiell/hopdeck/internal/identity"
	"github.com/SrZafkiell/hopdeck/internal/ports"
	"github.com/SrZafkiell/hopdeck/internal/profiles"
	"github.com/SrZafkiell/hopdeck/internal/settings"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// eventDecks carries a new Snapshot to the window whenever the decks folder or a choice
// changes.
const eventDecks = "decks"

// pollInterval is how often the decks folder is checked for changes.
const pollInterval = 2 * time.Second

// reasonNoProfile is the reason of every tunnel of a deck file that has no profile yet.
const reasonNoProfile = "No AWS profile is chosen for this deck file yet."

// checkTimeout bounds one identity check, so a hung network never blocks the window.
const checkTimeout = 30 * time.Second

// fallbackRegion is used for the identity check when neither the profile nor the
// tunnel gives a usable region.
const fallbackRegion = "us-east-1"

var regionPattern = regexp.MustCompile(`^[a-z]{2}(-[a-z]+)+-[0-9]{1,2}$`)

func init() {
	application.RegisterEvent[Snapshot](eventDecks)
}

// Snapshot is what the window shows of the decks folder.
type Snapshot struct {
	// Folder is the decks folder, so the window can say where deck files go.
	Folder string `json:"folder"`
	// Error is set when the folder itself cannot be read.
	Error string     `json:"error"`
	Decks []DeckFile `json:"decks"`
	// Notice tells the person about something Hopdeck did on its own, such as setting a
	// damaged settings file aside; empty when there is nothing to tell.
	Notice string `json:"notice"`
}

// DeckFile is one deck file: its tunnels, or the problems that keep it from loading.
type DeckFile struct {
	File string `json:"file"`
	Name string `json:"name"`
	// Profile is the local AWS profile chosen for this deck file; empty when none is.
	Profile string `json:"profile"`
	// SuggestedProfile is the profile the deck file suggests; empty when it suggests none.
	SuggestedProfile string        `json:"suggestedProfile"`
	Problems         []ProblemView `json:"problems"`
	Tunnels          []TunnelView  `json:"tunnels"`
}

// ProblemView is one problem of a deck file that cannot be used.
type ProblemView struct {
	Line  int    `json:"line"`
	Field string `json:"field"`
	Text  string `json:"text"`
}

// TunnelView is one tunnel as the window shows it. LocalPort is the port the tunnel uses
// on this computer, the one chosen for this computer or the deck file's; DeckPort is the
// deck file's, so the window can offer to go back to it.
type TunnelView struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Deck       string  `json:"deck"`
	DeckFile   string  `json:"deckFile"`
	Region     string  `json:"region"`
	JumpHost   string  `json:"jumpHost"`
	RemoteHost string  `json:"remoteHost"`
	RemotePort int     `json:"remotePort"`
	LocalPort  int     `json:"localPort"`
	DeckPort   int     `json:"deckPort"`
	Profile    *string `json:"profile"`
	State      string  `json:"state"`
	Reason     string  `json:"reason"`
}

// ProfileView is one AWS profile of this computer as the window lists it: its name and
// kind, never a credential.
type ProfileView struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// ProfileList is what the profile chooser shows.
type ProfileList struct {
	Profiles []ProfileView `json:"profiles"`
	// Error is set when the AWS configuration files cannot be read.
	Error string `json:"error"`
}

// IdentityView is the answer of an identity check as the window shows it: the state
// (valid, expired, needs-mfa, needs-sign-in or error), the account and the caller when
// valid, and the reason when not.
type IdentityView struct {
	State   string `json:"state"`
	Account string `json:"account"`
	Caller  string `json:"caller"`
	Reason  string `json:"reason"`
}

// PortView is the answer of a port check as the window shows it.
type PortView struct {
	Port int `json:"port"`
	// Free is true when a tunnel could listen on the port now.
	Free bool `json:"free"`
	// Reason says in plain words, naming the port, why it cannot be used; empty when it
	// is free.
	Reason string `json:"reason"`
	// Suggestion is a free port shortly after a port that cannot be used, one that no
	// other tunnel uses on this computer; 0 when there is none.
	Suggestion int `json:"suggestion"`
}

// DeckServiceOptions are what the deck service starts with.
type DeckServiceOptions struct {
	// Folder is the decks folder.
	Folder string
	// Notice is shown in the window until the person dismisses it.
	Notice string
	// Store keeps the choices; Settings are the ones loaded at start.
	Store    *settings.Store
	Settings settings.Settings
	// ProfileFiles are the AWS configuration files the profiles come from.
	ProfileFiles profiles.Files
	// Check asks AWS who a profile's credentials belong to. When nil, the AWS SDK does,
	// with the profile from ProfileFiles; tests set a fake.
	Check func(ctx context.Context, profile, region string) identity.Result
	// OpenFolder opens a folder in the system's file manager. When nil, Wails does; tests
	// set a fake.
	OpenFolder func(path string) error
	// ChooseFile shows the system's file dialog for a deck file to import and returns the
	// chosen path, or an empty one. When nil, Wails does; tests set a fake.
	ChooseFile func() (string, error)
	// Opener opens the sessions of tunnels. When nil, the app has none yet and every
	// Connect says so after its checks; tests set a fake.
	Opener Opener
}

// DeckService watches the decks folder, keeps the profile chosen for each deck file, and
// gives the window its content. It is the only place that turns the Go core's decks and
// profiles into what the window shows. Its exported methods other than the service
// lifecycle are what the window may call.
type DeckService struct {
	folder       string
	notice       string
	store        *settings.Store
	profileFiles profiles.Files
	check        func(ctx context.Context, profile, region string) identity.Result
	openFolder   func(path string) error
	chooseFile   func() (string, error)
	opener       Opener
	// emit sends a new snapshot to the window; main sets it once the app exists.
	emit func(Snapshot)

	// imports holds the deck file previewed for import, until it is added or dropped.
	imports importer

	// choosing serializes ChooseProfile and ChoosePort, which read, change and save the
	// settings.
	choosing sync.Mutex

	mu        sync.Mutex
	settings  settings.Settings
	files     []deck.File
	folderErr error
	snapshot  Snapshot
	stop      context.CancelFunc
	// runs are the tunnels the person asked for, by deck file and name.
	runs map[runKey]*run
}

// NewDeckService returns a service with the given options.
func NewDeckService(options DeckServiceOptions) *DeckService {
	current := options.Settings
	if current.Profiles == nil {
		current = settings.Defaults()
	}
	check := options.Check
	if check == nil {
		check = sdkCheck(options.ProfileFiles)
	}
	openFolder := options.OpenFolder
	if openFolder == nil {
		openFolder = openInFileManager
	}
	chooseFile := options.ChooseFile
	if chooseFile == nil {
		chooseFile = chooseDeckFile
	}
	var opener Opener = notBuilt{}
	if options.Opener != nil {
		opener = options.Opener
	}
	return &DeckService{
		folder:       options.Folder,
		notice:       options.Notice,
		store:        options.Store,
		profileFiles: options.ProfileFiles,
		check:        check,
		openFolder:   openFolder,
		chooseFile:   chooseFile,
		opener:       opener,
		settings:     current,
		snapshot:     Snapshot{Folder: options.Folder, Decks: []DeckFile{}, Notice: options.Notice},
		runs:         map[runKey]*run{},
	}
}

// Snapshot returns what the decks folder holds now.
func (s *DeckService) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot
}

// Profiles lists the AWS profiles of this computer by name and kind, read fresh from the
// AWS configuration files each time.
func (s *DeckService) Profiles() ProfileList {
	list := ProfileList{Profiles: []ProfileView{}}
	result, err := profiles.Discover(s.profileFiles)
	if err != nil {
		list.Error = err.Error()
		return list
	}
	for _, profile := range result.Profiles {
		list.Profiles = append(list.Profiles, ProfileView{Name: profile.Name, Kind: string(profile.Kind)})
	}
	return list
}

// ChooseProfile maps a loaded deck file to one of this computer's AWS profiles, or
// removes the mapping when profile is empty. The choice is kept in the settings, never
// in the deck file, and the window gets a new snapshot.
func (s *DeckService) ChooseProfile(deckFile, profile string) error {
	s.choosing.Lock()
	defer s.choosing.Unlock()

	if profile != "" {
		known, err := s.knownProfiles()
		if err != nil {
			return fmt.Errorf("the AWS configuration files cannot be read: %w", err)
		}
		if !known[profile] {
			return fmt.Errorf("the profile %q is not in your AWS configuration files", profile)
		}
	}

	s.mu.Lock()
	if !s.loaded(deckFile) {
		s.mu.Unlock()
		return fmt.Errorf("the deck file %q is not loaded", deckFile)
	}
	next := s.settings.Clone()
	s.mu.Unlock()

	if profile == "" {
		delete(next.Profiles, deckFile)
	} else {
		next.Profiles[deckFile] = profile
	}
	if err := s.store.Save(next); err != nil {
		return fmt.Errorf("the choice could not be saved: %w", err)
	}

	s.mu.Lock()
	s.settings = next
	// A failure of the deck file's tunnels may have been about the profile: the new
	// choice clears it. A running tunnel keeps its session until it is disconnected.
	s.forgetRuns(deckFile, "")
	s.mu.Unlock()
	s.refresh()
	return nil
}

// CheckProfile asks AWS who the credentials of one of this computer's profiles belong
// to, with sts:GetCallerIdentity, which needs no permission and changes nothing. region
// is used when the profile sets none; an empty or malformed region falls back to
// us-east-1. The credentials stay in memory for the check only.
func (s *DeckService) CheckProfile(profile, region string) IdentityView {
	known, err := s.knownProfiles()
	if err != nil {
		return IdentityView{State: string(identity.Failed), Reason: "The AWS configuration files cannot be read: " + err.Error()}
	}
	if !known[profile] {
		return IdentityView{State: string(identity.Failed), Reason: fmt.Sprintf("The profile %s is not in your AWS configuration files.", profile)}
	}
	if !regionPattern.MatchString(region) {
		region = fallbackRegion
	}
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	result := s.check(ctx, profile, region)
	return IdentityView{State: string(result.State), Account: result.Account, Caller: result.Caller, Reason: result.Reason}
}

// ChoosePort sets the local port one tunnel uses on this computer, in place of the deck
// file's; 0, or the deck file's own port, goes back to the deck file's. The choice is
// kept in the settings, never in the deck file, and the window gets a new snapshot. A
// port outside 1024-65535, or one that another tunnel already uses on this computer, is
// refused.
func (s *DeckService) ChoosePort(deckFile, tunnelName string, port int) error {
	s.choosing.Lock()
	defer s.choosing.Unlock()

	s.mu.Lock()
	found, ok := s.tunnelOf(deckFile, tunnelName)
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("the tunnel %q is not in a loaded deck file %q", tunnelName, deckFile)
	}
	if r := s.runs[runKey{deckFile, tunnelName}]; r != nil && r.running() {
		s.mu.Unlock()
		return fmt.Errorf("disconnect the tunnel %s before you change its port", tunnelName)
	}
	back := port == 0 || port == found.LocalPort
	if !back {
		if port < deck.MinLocalPort || port > deck.MaxLocalPort {
			s.mu.Unlock()
			return fmt.Errorf("the local port must be between %d and %d", deck.MinLocalPort, deck.MaxLocalPort)
		}
		if other, taken := s.portsInUse(deckFile, tunnelName)[port]; taken {
			s.mu.Unlock()
			return fmt.Errorf("port %d is already the local port of %s; pick a port that no other tunnel uses", port, other)
		}
	}
	next := s.settings.Clone()
	s.mu.Unlock()

	if back {
		delete(next.Ports[deckFile], tunnelName)
		if len(next.Ports[deckFile]) == 0 {
			delete(next.Ports, deckFile)
		}
	} else {
		if next.Ports[deckFile] == nil {
			next.Ports[deckFile] = map[string]int{}
		}
		next.Ports[deckFile][tunnelName] = port
	}
	if err := s.store.Save(next); err != nil {
		return fmt.Errorf("the choice could not be saved: %w", err)
	}

	s.mu.Lock()
	s.settings = next
	// A failure on the old port, such as a busy one, is cleared by the new choice.
	s.forgetRuns(deckFile, tunnelName)
	s.mu.Unlock()
	s.refresh()
	return nil
}

// CheckPort checks the local port a tunnel uses on this computer: whether the tunnel
// could listen on it now, or why not in plain words, with a free port to use instead.
// It listens on 127.0.0.1 only and lets go of the port at once.
func (s *DeckService) CheckPort(deckFile, tunnelName string) PortView {
	s.mu.Lock()
	found, ok := s.tunnelOf(deckFile, tunnelName)
	port := localPort(s.settings.Ports, deckFile, found)
	inUse := s.portsInUse(deckFile, tunnelName)
	s.mu.Unlock()
	if !ok {
		return PortView{Reason: fmt.Sprintf("The tunnel %s is not in a loaded deck file %s.", tunnelName, deckFile)}
	}

	if err := ports.Check(port); err != nil {
		avoid := func(candidate int) bool {
			_, taken := inUse[candidate]
			return taken
		}
		return PortView{Port: port, Reason: err.Error(), Suggestion: ports.Suggest(port, avoid)}
	}
	return PortView{Port: port, Free: true}
}

// OpenDecksFolder opens the decks folder in the system's file manager, creating it first
// when it is missing. It takes no path from the window, so the window can open this one
// folder and nothing else.
func (s *DeckService) OpenDecksFolder() error {
	// The system's own message for this case does not name the cause.
	if info, err := os.Stat(s.folder); err == nil && !info.IsDir() {
		return errors.New("the decks folder cannot be created: a file of the same name is in its place; move or rename that file")
	}
	if err := os.MkdirAll(s.folder, 0o700); err != nil {
		return fmt.Errorf("the decks folder cannot be created: %w", err)
	}
	if err := s.openFolder(s.folder); err != nil {
		return fmt.Errorf("the decks folder cannot be opened: %w", err)
	}
	return nil
}

// openInFileManager opens a folder in the system's file manager through Wails, which
// starts Explorer on Windows and the desktop's file manager on Linux.
func openInFileManager(path string) error {
	app := application.Get()
	if app == nil {
		return errors.New("the application is not running")
	}
	return app.Env.OpenFileManager(path, false)
}

// tunnelOf finds a tunnel of a loaded deck file. The caller holds s.mu.
func (s *DeckService) tunnelOf(deckFile, tunnelName string) (deck.Tunnel, bool) {
	for _, file := range s.files {
		if file.Name != deckFile || file.Err != nil {
			continue
		}
		for _, tunnel := range file.Deck.Tunnels {
			if tunnel.Name == tunnelName {
				return tunnel, true
			}
		}
	}
	return deck.Tunnel{}, false
}

// portsInUse maps the local port of every tunnel of the loaded deck files, other than the
// one named, to words that name that tunnel. The caller holds s.mu.
func (s *DeckService) portsInUse(deckFile, tunnelName string) map[int]string {
	inUse := map[int]string{}
	for _, file := range s.files {
		if file.Err != nil {
			continue
		}
		for _, tunnel := range file.Deck.Tunnels {
			if file.Name == deckFile && tunnel.Name == tunnelName {
				continue
			}
			inUse[localPort(s.settings.Ports, file.Name, tunnel)] = fmt.Sprintf("the tunnel %s of the deck %s", tunnel.Name, file.Deck.Name)
		}
	}
	return inUse
}

// localPort is the port a tunnel uses on this computer: the one chosen for this computer,
// or the deck file's.
func localPort(chosen map[string]map[string]int, deckFile string, tunnel deck.Tunnel) int {
	if port, ok := chosen[deckFile][tunnel.Name]; ok {
		return port
	}
	return tunnel.LocalPort
}

// sdkCheck checks a profile with the AWS SDK: it loads the profile from the AWS files
// and asks STS who the caller is.
func sdkCheck(files profiles.Files) func(ctx context.Context, profile, region string) identity.Result {
	return func(ctx context.Context, profile, region string) identity.Result {
		cfg, err := awssdk.LoadProfile(ctx, profile, files, region)
		if err != nil {
			return identity.FromError(err)
		}
		return identity.Checker{}.Check(ctx, awssdk.NewSTS(cfg))
	}
}

// ServiceStartup starts watching the decks folder when the app starts.
func (s *DeckService) ServiceStartup(_ context.Context, _ application.ServiceOptions) error {
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.stop = cancel
	s.mu.Unlock()
	go deck.Watch(ctx, s.folder, pollInterval, s.update)
	return nil
}

// ServiceShutdown stops watching when the app ends, and stops every tunnel it runs.
func (s *DeckService) ServiceShutdown() error {
	s.mu.Lock()
	if s.stop != nil {
		s.stop()
	}
	ends := s.stopAllRuns()
	s.mu.Unlock()
	var failed []error
	for _, end := range ends {
		if err := end.finish(); err != nil {
			failed = append(failed, err)
		}
	}
	return errors.Join(failed...)
}

// update takes the deck files Watch reports and refreshes the window. A tunnel that runs
// while its deck file changes it, or no longer holds it, is stopped.
func (s *DeckService) update(files []deck.File, err error) {
	s.mu.Lock()
	s.files = files
	s.folderErr = err
	ends := s.reconcileRuns()
	s.mu.Unlock()
	for _, end := range ends {
		// The tunnel shows as disconnected either way; a session that could not be ended
		// in AWS ends with its idle timeout.
		_ = end.finish()
	}
	s.refresh()
}

// refresh rebuilds the snapshot from the latest deck files, choices and tunnels, and
// sends it.
func (s *DeckService) refresh() {
	// When the AWS files cannot be read, known stays nil and a chosen profile is not
	// flagged as missing; the chooser shows the error instead.
	known, _ := s.knownProfiles()
	s.mu.Lock()
	snapshot := applyRuns(snapshotOf(s.folder, s.files, s.folderErr, s.settings, known), s.runStatuses())
	snapshot.Notice = s.notice
	s.snapshot = snapshot
	emit := s.emit
	s.mu.Unlock()
	if emit != nil {
		emit(snapshot)
	}
}

func (s *DeckService) knownProfiles() (map[string]bool, error) {
	result, err := profiles.Discover(s.profileFiles)
	if err != nil {
		return nil, err
	}
	known := make(map[string]bool, len(result.Profiles))
	for _, profile := range result.Profiles {
		known[profile.Name] = true
	}
	return known, nil
}

// loaded reports whether deckFile is a deck file that loaded. The caller holds s.mu.
func (s *DeckService) loaded(deckFile string) bool {
	for _, file := range s.files {
		if file.Name == deckFile && file.Err == nil {
			return true
		}
	}
	return false
}

// snapshotOf turns the files of the decks folder and the choices of this computer (the
// profile of each deck file, the local port of a tunnel) into what the window shows. A
// tunnel is idle until the tunnel engine (M04) exists; its reason says when no profile is
// chosen or the chosen one is missing. known is nil when the AWS files could not be read.
func snapshotOf(folder string, files []deck.File, err error, chosen settings.Settings, known map[string]bool) Snapshot {
	snapshot := Snapshot{Folder: folder, Decks: []DeckFile{}}
	if err != nil {
		snapshot.Error = err.Error()
		return snapshot
	}
	for _, file := range files {
		view := DeckFile{File: file.Name, Name: file.Name, Problems: []ProblemView{}, Tunnels: []TunnelView{}}
		if file.Err != nil {
			view.Problems = problemsOf(file.Err)
			snapshot.Decks = append(snapshot.Decks, view)
			continue
		}
		view.Name = file.Deck.Name
		view.Profile = chosen.Profiles[file.Name]
		view.SuggestedProfile = file.Deck.Profile

		var profile *string
		reason := ""
		switch {
		case view.Profile == "":
			reason = reasonNoProfile
		case known != nil && !known[view.Profile]:
			name := view.Profile
			profile = &name
			reason = fmt.Sprintf("The AWS profile %s chosen for this deck file is not in your AWS configuration files.", view.Profile)
		default:
			name := view.Profile
			profile = &name
		}
		for _, tunnel := range file.Deck.Tunnels {
			view.Tunnels = append(view.Tunnels, TunnelView{
				ID:         file.Name + "/" + tunnel.Name,
				Name:       tunnel.Name,
				Deck:       file.Deck.Name,
				DeckFile:   file.Name,
				Region:     tunnel.Region,
				JumpHost:   jumpHostText(tunnel.JumpHost),
				RemoteHost: tunnel.Remote.Host,
				RemotePort: tunnel.Remote.Port,
				LocalPort:  localPort(chosen.Ports, file.Name, tunnel),
				DeckPort:   tunnel.LocalPort,
				Profile:    profile,
				State:      "idle",
				Reason:     reason,
			})
		}
		snapshot.Decks = append(snapshot.Decks, view)
	}
	return snapshot
}

func problemsOf(err error) []ProblemView {
	var deckErr *deck.Error
	if !errors.As(err, &deckErr) {
		return []ProblemView{{Text: err.Error()}}
	}
	problems := make([]ProblemView, 0, len(deckErr.Problems))
	for _, problem := range deckErr.Problems {
		problems = append(problems, ProblemView{Line: problem.Line, Field: problem.Field, Text: problem.Text})
	}
	return problems
}

// jumpHostText writes a jump host the way the window shows it: the instance ID, or the
// tags as tag:Name=value, sorted by name.
func jumpHostText(jumpHost deck.JumpHost) string {
	if jumpHost.InstanceID != "" {
		return jumpHost.InstanceID
	}
	names := make([]string, 0, len(jumpHost.Tags))
	for name := range jumpHost.Tags {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("tag:%s=%s", name, jumpHost.Tags[name]))
	}
	return strings.Join(parts, ", ")
}
