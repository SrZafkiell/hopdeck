package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"

	"github.com/SrZafkiell/hopdeck/internal/deck"
	"github.com/SrZafkiell/hopdeck/internal/identity"
	"github.com/SrZafkiell/hopdeck/internal/ports"
	"github.com/SrZafkiell/hopdeck/internal/tunnel"
)

// Opener opens the Session Manager side of one tunnel on a local port that the deck
// service has already reserved, and returns the open link. The tunnel engine (step
// M04-03) implements it; tests use a fake.
type Opener interface {
	// Open starts the session and forwards the connections of request.Listener through
	// it. From the call on, the opener owns the listener: it closes it with the link, or
	// before it returns an error. Open stops early, with an error, when ctx ends.
	Open(ctx context.Context, request OpenRequest) (Link, error)
}

// OpenRequest is what the engine needs to open one tunnel.
type OpenRequest struct {
	// Profile is the local AWS profile chosen for the tunnel's deck file.
	Profile string
	// Region is the tunnel's region.
	Region string
	Tunnel deck.Tunnel
	// Listener is the tunnel's reserved port on 127.0.0.1.
	Listener net.Listener
}

// Link is an open tunnel.
type Link interface {
	// Close ends the session in AWS and stops listening on the local port.
	Close() error
}

// errNotBuilt is why this build opens no tunnel: the Session Manager client (step
// M04-03) is not part of it yet.
var errNotBuilt = errors.New("this build of Hopdeck cannot open tunnels yet: its Session Manager part is still being built")

// notBuilt is the opener of a build without the tunnel engine. A Connect passes its
// checks and then stops with errNotBuilt, so the window never shows a tunnel as open
// when it is not.
type notBuilt struct{}

func (notBuilt) Open(_ context.Context, request OpenRequest) (Link, error) {
	_ = request.Listener.Close()
	return nil, errNotBuilt
}

// The reasons the deck service gives itself when it stops a tunnel.
const (
	reasonDeckChanged = "Disconnected because its deck file changed. Connect to open it with the new settings."
	reasonClosing     = "Disconnected because Hopdeck is closing."
)

// runKey names a tunnel the person asked for: its deck file and its name.
type runKey struct {
	file, name string
}

// run is a tunnel the person asked for: its state machine, the attempt in progress and,
// once the tunnel is open, its link.
type run struct {
	machine *tunnel.Machine
	// attempt counts the Connects and Disconnects; the work of an older attempt does not
	// touch the run.
	attempt int
	cancel  context.CancelFunc
	link    Link
	// port is the local port of the attempt, and definition the tunnel as it was when it
	// started, so a change to its deck file stops it.
	port       int
	definition string
}

// running reports whether a run holds or is getting a session.
func (r *run) running() bool {
	switch r.machine.Status().State {
	case tunnel.Checking, tunnel.Starting, tunnel.Connected, tunnel.Reconnecting:
		return true
	}
	return false
}

// openJob is the work of one Connect, with what it needs from the time it was asked.
type openJob struct {
	key     runKey
	run     *run
	attempt int
	tunnel  deck.Tunnel
	deck    string
	profile string
	port    int
}

// ending is what is left to do outside the lock to stop a run: cancel its attempt and
// close its link.
type ending struct {
	cancel context.CancelFunc
	link   Link
}

// Connect asks for one tunnel. It answers at once; the checks and the session run in the
// background, and the window follows them in the snapshots. First the local port: a port
// that another tunnel of this window uses is named as such, and the port is reserved on
// 127.0.0.1. Then the credentials of the deck file's profile, checked with STS. Then the
// engine opens the session on the reserved port. Connect refuses a tunnel that is not
// loaded or that is already running.
func (s *DeckService) Connect(deckFile, tunnelName string) error {
	key := runKey{deckFile, tunnelName}
	s.mu.Lock()
	found, ok := s.tunnelOf(deckFile, tunnelName)
	if !ok {
		s.mu.Unlock()
		return fmt.Errorf("the tunnel %q is not in a loaded deck file %q", tunnelName, deckFile)
	}
	r := s.runs[key]
	if r == nil {
		r = &run{machine: tunnel.New()}
		s.runs[key] = r
	}
	if _, err := r.machine.Fire(tunnel.Connect, ""); err != nil {
		state := r.machine.Status().State
		s.mu.Unlock()
		return fmt.Errorf("the tunnel %s is already %s", tunnelName, state)
	}
	// #nosec G118 -- the run keeps cancel, and stopping the run calls it (ending.finish)
	ctx, cancel := context.WithCancel(context.Background())
	r.attempt++
	r.cancel = cancel
	r.link = nil
	r.port = localPort(s.settings.Ports, deckFile, found)
	r.definition = definitionOf(found)
	job := openJob{
		key:     key,
		run:     r,
		attempt: r.attempt,
		tunnel:  found,
		deck:    s.deckName(deckFile),
		profile: s.settings.Profiles[deckFile],
		port:    r.port,
	}
	s.mu.Unlock()
	s.refresh()
	go s.open(ctx, job)
	return nil
}

// Disconnect stops a tunnel: an attempt in progress is cancelled, and an open tunnel's
// session is ended in AWS. The tunnel is idle afterwards whatever ending the session
// answered; an error then says that the session may still be open in AWS.
func (s *DeckService) Disconnect(deckFile, tunnelName string) error {
	s.mu.Lock()
	r := s.runs[runKey{deckFile, tunnelName}]
	if r == nil {
		s.mu.Unlock()
		return fmt.Errorf("the tunnel %s is not running", tunnelName)
	}
	end, err := s.stopRun(r, "")
	s.mu.Unlock()
	if err != nil {
		return fmt.Errorf("the tunnel %s is not running", tunnelName)
	}
	err = end.finish()
	s.refresh()
	return err
}

// open does the work of one Connect. Every step reports to the run only while its
// attempt is the current one, so a Disconnect, or a new Connect after it, is never
// undone by an older attempt that ends late.
func (s *DeckService) open(ctx context.Context, job openJob) {
	fail := func(reason string) { s.fire(job, tunnel.Errored, reason) }
	if job.profile == "" {
		fail(reasonNoProfile)
		return
	}
	if other := s.portUser(job.key, job.port); other != "" {
		fail(fmt.Sprintf("Port %d on this computer is already used by %s. Disconnect it first, or pick another port for this tunnel.", job.port, other))
		return
	}
	listener, err := ports.Reserve(job.port)
	if err != nil {
		fail(err.Error())
		return
	}
	view := s.CheckProfile(job.profile, job.tunnel.Region)
	if view.State != string(identity.Valid) {
		_ = listener.Close()
		fail(view.Reason)
		return
	}
	if !s.fire(job, tunnel.Checked, "") {
		_ = listener.Close()
		return
	}

	link, err := s.opener.Open(ctx, OpenRequest{
		Profile:  job.profile,
		Region:   job.tunnel.Region,
		Tunnel:   job.tunnel,
		Listener: listener,
	})
	if err != nil {
		fail(sentence(err.Error()))
		return
	}
	s.mu.Lock()
	current := job.run.attempt == job.attempt
	if current {
		if _, err := job.run.machine.Fire(tunnel.Opened, ""); err != nil {
			current = false
		} else {
			job.run.link = link
		}
	}
	s.mu.Unlock()
	if !current {
		// Stopped while the session was opening: end it at once.
		_ = link.Close()
		return
	}
	s.refresh()
}

// fire applies an event of an attempt to its run and sends a new snapshot. It does
// nothing, and reports false, when a Disconnect or a newer Connect replaced the attempt,
// or when the table refuses the event.
func (s *DeckService) fire(job openJob, event tunnel.Event, reason string) bool {
	s.mu.Lock()
	ok := job.run.attempt == job.attempt
	if ok {
		_, err := job.run.machine.Fire(event, reason)
		ok = err == nil
	}
	s.mu.Unlock()
	if ok {
		s.refresh()
	}
	return ok
}

// stopRun moves a run to idle, with reason or the table's own, and takes its attempt and
// link away, which the returned ending then cancels and closes outside the lock. It fails
// for a run that is not running. The caller holds s.mu.
func (s *DeckService) stopRun(r *run, reason string) (ending, error) {
	if _, err := r.machine.Fire(tunnel.Disconnect, reason); err != nil {
		return ending{}, err
	}
	r.attempt++
	end := ending{cancel: r.cancel, link: r.link}
	r.cancel, r.link = nil, nil
	return end, nil
}

// finish cancels the attempt and closes the link of a stopped run.
func (e ending) finish() error {
	if e.cancel != nil {
		e.cancel()
	}
	if e.link == nil {
		return nil
	}
	if err := e.link.Close(); err != nil {
		return fmt.Errorf("the session may still be open in AWS: %w", err)
	}
	return nil
}

// reconcileRuns stops the tunnels whose deck file changed under them or no longer holds
// them, and forgets the runs of tunnels that are gone. It returns what is left to do
// outside the lock. The caller holds s.mu, with s.files already updated.
func (s *DeckService) reconcileRuns() []ending {
	var ends []ending
	for key, r := range s.runs {
		found, ok := s.tunnelOf(key.file, key.name)
		if ok && (!r.running() || definitionOf(found) == r.definition) {
			continue
		}
		if r.running() {
			if end, err := s.stopRun(r, reasonDeckChanged); err == nil {
				ends = append(ends, end)
			}
		}
		if !ok {
			delete(s.runs, key)
		}
	}
	return ends
}

// stopAllRuns stops every running tunnel, as the app closes. The caller holds s.mu.
func (s *DeckService) stopAllRuns() []ending {
	var ends []ending
	for _, r := range s.runs {
		if end, err := s.stopRun(r, reasonClosing); err == nil {
			ends = append(ends, end)
		}
	}
	return ends
}

// forgetRuns drops the runs of a deck file, or of one of its tunnels when name is not
// empty, that are not running, so a choice that fixes a failure clears it. The caller
// holds s.mu.
func (s *DeckService) forgetRuns(deckFile, name string) {
	for key, r := range s.runs {
		if key.file == deckFile && (name == "" || key.name == name) && !r.running() {
			delete(s.runs, key)
		}
	}
}

// portUser names the running tunnel, other than key, that uses port, or returns "".
func (s *DeckService) portUser(key runKey, port int) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for other, r := range s.runs {
		if other != key && r.port == port && r.running() {
			return fmt.Sprintf("the tunnel %s of the deck %s", other.name, s.deckName(other.file))
		}
	}
	return ""
}

// deckName is the name inside a loaded deck file, or the file's name. The caller holds
// s.mu.
func (s *DeckService) deckName(deckFile string) string {
	for _, file := range s.files {
		if file.Name == deckFile && file.Deck != nil {
			return file.Deck.Name
		}
	}
	return deckFile
}

// runStatuses returns the state of every tunnel the person asked for. The caller holds
// s.mu.
func (s *DeckService) runStatuses() map[runKey]tunnel.Status {
	statuses := make(map[runKey]tunnel.Status, len(s.runs))
	for key, r := range s.runs {
		statuses[key] = r.machine.Status()
	}
	return statuses
}

// applyRuns puts the state of each tunnel the person asked for into a snapshot. A tunnel
// without a run stays idle with the snapshot's reason, and so does an idle run whose
// deck file has a profile problem, because that says what to fix first.
func applyRuns(snapshot Snapshot, statuses map[runKey]tunnel.Status) Snapshot {
	for i := range snapshot.Decks {
		for j := range snapshot.Decks[i].Tunnels {
			view := &snapshot.Decks[i].Tunnels[j]
			status, ok := statuses[runKey{view.DeckFile, view.Name}]
			if !ok || (status.State == tunnel.Idle && view.Reason != "") {
				continue
			}
			view.State, view.Reason = string(status.State), status.Reason
		}
	}
	return snapshot
}

// definitionOf writes down where a tunnel goes, to notice that its deck file changed it.
func definitionOf(t deck.Tunnel) string {
	return fmt.Sprintf("%s|%s|%s|%d|%d", t.Region, jumpHostText(t.JumpHost), t.Remote.Host, t.Remote.Port, t.LocalPort)
}

// sentence starts a Go error message with a capital letter and ends it with a period, so
// it reads like the other reasons of a tunnel.
func sentence(text string) string {
	if text == "" {
		return text
	}
	text = strings.ToUpper(text[:1]) + text[1:]
	if !strings.HasSuffix(text, ".") {
		text += "."
	}
	return text
}
