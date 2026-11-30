package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/SrZafkiell/hopdeck/internal/deck"
	"github.com/SrZafkiell/hopdeck/internal/identity"
	"github.com/SrZafkiell/hopdeck/internal/tunnel"
)

// fakeOpener stands in for the tunnel engine. It records the requests, answers with err
// when set, and can hold a call until a channel closes.
type fakeOpener struct {
	mu       sync.Mutex
	err      error
	holds    []chan struct{} // the i-th call waits for holds[i] when it is not nil
	late     bool            // a held call that is cancelled still returns a link
	requests []OpenRequest
	links    []*fakeLink
}

func (o *fakeOpener) Open(ctx context.Context, request OpenRequest) (Link, error) {
	o.mu.Lock()
	call := len(o.requests)
	o.requests = append(o.requests, request)
	var hold chan struct{}
	if call < len(o.holds) {
		hold = o.holds[call]
	}
	err, late := o.err, o.late
	o.mu.Unlock()

	if hold != nil {
		select {
		case <-hold:
		case <-ctx.Done():
			// The opener owns the listener: a cancelled call lets the port go at once.
			request.Listener.Close()
			if !late {
				return nil, ctx.Err()
			}
			<-hold
			return o.link(nil), nil
		}
	}
	if err != nil {
		request.Listener.Close()
		return nil, err
	}
	return o.link(request.Listener), nil
}

func (o *fakeOpener) link(listener net.Listener) *fakeLink {
	o.mu.Lock()
	defer o.mu.Unlock()
	link := &fakeLink{listener: listener}
	o.links = append(o.links, link)
	return link
}

func (o *fakeOpener) calls() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.requests)
}

// fakeLink is an open tunnel of the fake opener: it holds the listener until closed.
type fakeLink struct {
	mu       sync.Mutex
	listener net.Listener
	closes   int
}

func (l *fakeLink) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.closes++
	if l.listener != nil {
		return l.listener.Close()
	}
	return nil
}

func (l *fakeLink) closed() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.closes
}

// tunnelFixture is the fixture with a fake engine and a fake credential check, so no
// test reaches AWS, and with free ports chosen for both tunnels of the team deck file.
type tunnelFixture struct {
	*fixture
	opener *fakeOpener
	ports  map[string]int

	mu     sync.Mutex
	checks int
	result identity.Result
}

func newTunnelFixture(t *testing.T) *tunnelFixture {
	t.Helper()
	f := &tunnelFixture{fixture: newFixture(t), opener: &fakeOpener{}, ports: map[string]int{}}
	f.result = identity.Result{State: identity.Valid, Account: "123456789012", Caller: "arn:aws:iam::123456789012:user/example-user"}
	f.service.check = func(ctx context.Context, profile, region string) identity.Result {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.checks++
		return f.result
	}
	f.service.opener = f.opener
	if err := f.service.ChooseProfile("team.hopdeck.yaml", "example-dev"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"orders-db", "web"} {
		port := freePort(t)
		for port == f.ports["orders-db"] {
			port = freePort(t)
		}
		if err := f.service.ChoosePort("team.hopdeck.yaml", name, port); err != nil {
			t.Fatal(err)
		}
		f.ports[name] = port
	}
	return f
}

// checkCount is how many credential checks ran.
func (f *tunnelFixture) checkCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.checks
}

// answer sets what the credential check answers.
func (f *tunnelFixture) answer(result identity.Result) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.result = result
}

// freePort returns a port of 127.0.0.1 that nothing listens on now.
func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// portHeld reports whether something listens on 127.0.0.1:port.
func portHeld(port int) bool {
	listener, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return true
	}
	listener.Close()
	return false
}

// waitState waits for a tunnel of the team deck file to reach a state and returns its
// view.
func (f *tunnelFixture) waitState(t *testing.T, name string, state tunnel.State) TunnelView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		view := f.tunnelView(t, name)
		if view.State == string(state) {
			return view
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s is %s (%s), want %s", name, view.State, view.Reason, state)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestConnectAndDisconnect(t *testing.T) {
	f := newTunnelFixture(t)
	port := f.ports["orders-db"]
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	connected := f.waitState(t, "orders-db", tunnel.Connected)
	if connected.Reason != "Traffic to the local address goes through the jump host." {
		t.Fatalf("reason: %q", connected.Reason)
	}
	if f.checkCount() != 1 {
		t.Fatalf("credential checks: %d", f.checkCount())
	}
	request := f.opener.requests[0]
	if request.Profile != "example-dev" || request.Region != "us-east-1" || request.Tunnel.Name != "orders-db" {
		t.Fatalf("request: %+v", request)
	}
	if got := request.Listener.Addr().String(); got != "127.0.0.1:"+strconv.Itoa(port) {
		t.Fatalf("listener on %s", got)
	}
	if !portHeld(port) {
		t.Fatal("the local port is not held while connected")
	}
	// The other tunnel of the file is untouched.
	if web := f.tunnelView(t, "web"); web.State != "idle" {
		t.Fatalf("web: %+v", web)
	}

	if err := f.service.Disconnect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	idle := f.waitState(t, "orders-db", tunnel.Idle)
	if idle.Reason != "Disconnected. Connect to open it again." {
		t.Fatalf("reason: %q", idle.Reason)
	}
	if f.opener.links[0].closed() != 1 || portHeld(port) {
		t.Fatal("the session was not ended or the port is still held")
	}
	// It connects again.
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Connected)
}

func TestTwoTunnelsAtOnce(t *testing.T) {
	f := newTunnelFixture(t)
	for _, name := range []string{"orders-db", "web"} {
		if err := f.service.Connect("team.hopdeck.yaml", name); err != nil {
			t.Fatal(err)
		}
	}
	f.waitState(t, "orders-db", tunnel.Connected)
	f.waitState(t, "web", tunnel.Connected)
	if !portHeld(f.ports["orders-db"]) || !portHeld(f.ports["web"]) {
		t.Fatal("both ports should be held")
	}
	if err := f.service.Disconnect("team.hopdeck.yaml", "web"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "web", tunnel.Idle)
	if f.tunnelView(t, "orders-db").State != "connected" || !portHeld(f.ports["orders-db"]) {
		t.Fatal("disconnecting one tunnel touched the other")
	}
}

func TestConnectSaysWhenThePortIsBusy(t *testing.T) {
	f := newTunnelFixture(t)
	port := f.ports["orders-db"]
	held, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()

	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	failed := f.waitState(t, "orders-db", tunnel.Failed)
	if !strings.Contains(failed.Reason, strconv.Itoa(port)) {
		t.Fatalf("the reason does not name the port: %q", failed.Reason)
	}
	if f.opener.calls() != 0 || f.checkCount() != 0 {
		t.Fatalf("calls after a busy port: opener %d, checks %d", f.opener.calls(), f.checkCount())
	}
}

func TestConnectNamesHopdecksOwnTunnel(t *testing.T) {
	f := newTunnelFixture(t)
	port := f.ports["orders-db"]
	// Another deck file whose tunnel wants the same local port.
	other := fmt.Sprintf("version: 1\nname: Other\nregion: us-east-1\ntunnels:\n  - name: cache\n    jump_host:\n      instance_id: i-1234567890abcdef0\n    remote:\n      port: 6379\n    local_port: %d\n", port)
	if err := os.WriteFile(strings.Replace(f.deckPath, "team.hopdeck.yaml", "other.hopdeck.yaml", 1), []byte(other), 0o600); err != nil {
		t.Fatal(err)
	}
	f.service.update(deck.ReadFolder(f.service.folder))
	if err := f.service.ChooseProfile("other.hopdeck.yaml", "example-dev"); err != nil {
		t.Fatal(err)
	}

	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Connected)
	if err := f.service.Connect("other.hopdeck.yaml", "cache"); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("Port %d on this computer is already used by the tunnel orders-db of the deck Team databases. Disconnect it first, or pick another port for this tunnel.", port)
	deadline := time.Now().Add(5 * time.Second)
	for {
		var cache TunnelView
		for _, file := range f.service.Snapshot().Decks {
			if file.File == "other.hopdeck.yaml" {
				cache = file.Tunnels[0]
			}
		}
		if cache.State == "failed" {
			if cache.Reason != want {
				t.Fatalf("reason %q, want %q", cache.Reason, want)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("cache is %s", cache.State)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestConnectChecksTheCredentials(t *testing.T) {
	f := newTunnelFixture(t)
	f.answer(identity.Result{State: identity.NeedsMFA, Reason: "This profile asks for an MFA code before it can be used."})
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	failed := f.waitState(t, "orders-db", tunnel.Failed)
	if failed.Reason != "This profile asks for an MFA code before it can be used." {
		t.Fatalf("reason: %q", failed.Reason)
	}
	if f.opener.calls() != 0 || portHeld(f.ports["orders-db"]) {
		t.Fatal("no session should start, and the port should be free again")
	}
}

func TestConnectWithoutAProfile(t *testing.T) {
	f := newTunnelFixture(t)
	if err := f.service.ChooseProfile("team.hopdeck.yaml", ""); err != nil {
		t.Fatal(err)
	}
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	failed := f.waitState(t, "orders-db", tunnel.Failed)
	if failed.Reason != reasonNoProfile || f.checkCount() != 0 || f.opener.calls() != 0 {
		t.Fatalf("failed %+v, checks %d, opener %d", failed, f.checkCount(), f.opener.calls())
	}
	// Choosing a profile clears the failure.
	if err := f.service.ChooseProfile("team.hopdeck.yaml", "example-dev"); err != nil {
		t.Fatal(err)
	}
	if view := f.tunnelView(t, "orders-db"); view.State != "idle" || view.Reason != "" {
		t.Fatalf("after choosing a profile: %+v", view)
	}
}

func TestConnectWhenTheSessionCannotOpen(t *testing.T) {
	f := newTunnelFixture(t)
	f.opener.err = errors.New("ssm:StartSession: denied: not authorized")
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	failed := f.waitState(t, "orders-db", tunnel.Failed)
	if failed.Reason != "Ssm:StartSession: denied: not authorized." {
		t.Fatalf("reason: %q", failed.Reason)
	}
	if portHeld(f.ports["orders-db"]) {
		t.Fatal("the port is still held")
	}
	// A failed tunnel connects again.
	f.opener.mu.Lock()
	f.opener.err = nil
	f.opener.mu.Unlock()
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Connected)
}

func TestDisconnectWhileStarting(t *testing.T) {
	f := newTunnelFixture(t)
	f.opener.holds = []chan struct{}{make(chan struct{})}
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Starting)
	if err := f.service.Disconnect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	idle := f.waitState(t, "orders-db", tunnel.Idle)
	if idle.Reason != "Stopped before the session opened." {
		t.Fatalf("reason: %q", idle.Reason)
	}
	deadline := time.Now().Add(5 * time.Second)
	for portHeld(f.ports["orders-db"]) {
		if time.Now().After(deadline) {
			t.Fatal("the cancelled attempt kept the port")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if len(f.opener.links) != 0 {
		t.Fatal("a link was kept")
	}
}

func TestALateAttemptDoesNotUndoANewOne(t *testing.T) {
	f := newTunnelFixture(t)
	first, second := make(chan struct{}), make(chan struct{})
	f.opener.holds = []chan struct{}{first, second}
	f.opener.late = true
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Starting)
	if err := f.service.Disconnect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Idle)
	// A new Connect is opening while the first attempt is still out.
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Starting)

	// The first attempt comes back with a link after all, while the new one is still
	// starting: its link is ended at once and the tunnel stays where it was.
	close(first)
	deadline := time.Now().Add(5 * time.Second)
	for {
		f.opener.mu.Lock()
		count := len(f.opener.links)
		f.opener.mu.Unlock()
		if count == 1 && f.opener.links[0].closed() == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the late link was not ended: %d links", count)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if view := f.tunnelView(t, "orders-db"); view.State != "starting" {
		t.Fatalf("the late attempt moved the tunnel: %+v", view)
	}

	// The new attempt opens, and its own link is the one Disconnect ends.
	close(second)
	f.waitState(t, "orders-db", tunnel.Connected)
	if err := f.service.Disconnect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	if f.opener.links[1].closed() != 1 || f.opener.links[0].closed() != 1 {
		t.Fatalf("closes: late %d, new %d", f.opener.links[0].closed(), f.opener.links[1].closed())
	}
}

func TestABuildWithoutTheEngineSaysSo(t *testing.T) {
	f := newTunnelFixture(t)
	f.service.opener = notBuilt{}
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	failed := f.waitState(t, "orders-db", tunnel.Failed)
	if failed.Reason != "This build of Hopdeck cannot open tunnels yet: its Session Manager part is still being built." {
		t.Fatalf("reason: %q", failed.Reason)
	}
	if portHeld(f.ports["orders-db"]) {
		t.Fatal("the port is still held")
	}
}

func TestADeckFileChangeStopsItsTunnel(t *testing.T) {
	f := newTunnelFixture(t)
	for _, name := range []string{"orders-db", "web"} {
		if err := f.service.Connect("team.hopdeck.yaml", name); err != nil {
			t.Fatal(err)
		}
		f.waitState(t, name, tunnel.Connected)
	}
	// orders-db now goes elsewhere; web is unchanged and keeps running.
	changed := strings.Replace(goodDeck, "orders.db.example.internal", "orders2.db.example.internal", 1)
	if err := os.WriteFile(f.deckPath, []byte(changed), 0o600); err != nil {
		t.Fatal(err)
	}
	f.service.update(deck.ReadFolder(f.service.folder))
	stopped := f.tunnelView(t, "orders-db")
	if stopped.State != "idle" || stopped.Reason != reasonDeckChanged {
		t.Fatalf("orders-db: %+v", stopped)
	}
	if f.tunnelView(t, "web").State != "connected" {
		t.Fatal("the unchanged tunnel was stopped")
	}

	// The file goes away: its running tunnel is stopped and forgotten.
	if err := os.Remove(f.deckPath); err != nil {
		t.Fatal(err)
	}
	f.service.update(deck.ReadFolder(f.service.folder))
	f.service.mu.Lock()
	left := len(f.service.runs)
	f.service.mu.Unlock()
	if left != 0 {
		t.Fatalf("runs left: %d", left)
	}
	for i, link := range f.opener.links {
		if link.closed() != 1 {
			t.Fatalf("link %d closed %d times", i, link.closed())
		}
	}
}

func TestChoosePortWhileConnected(t *testing.T) {
	f := newTunnelFixture(t)
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Connected)
	err := f.service.ChoosePort("team.hopdeck.yaml", "orders-db", freePort(t))
	if err == nil || err.Error() != "disconnect the tunnel orders-db before you change its port" {
		t.Fatalf("error: %v", err)
	}
}

func TestShutdownStopsEveryTunnel(t *testing.T) {
	f := newTunnelFixture(t)
	for _, name := range []string{"orders-db", "web"} {
		if err := f.service.Connect("team.hopdeck.yaml", name); err != nil {
			t.Fatal(err)
		}
		f.waitState(t, name, tunnel.Connected)
	}
	if err := f.service.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	for i, link := range f.opener.links {
		if link.closed() != 1 {
			t.Fatalf("link %d closed %d times", i, link.closed())
		}
	}
	// The window is closing, so it gets no new snapshot: the runs themselves say it.
	f.service.mu.Lock()
	defer f.service.mu.Unlock()
	for key, r := range f.service.runs {
		if status := r.machine.Status(); status.State != tunnel.Idle || status.Reason != reasonClosing {
			t.Fatalf("%s: %+v", key.name, status)
		}
	}
}

func TestConnectAndDisconnectRefuse(t *testing.T) {
	f := newTunnelFixture(t)
	if err := f.service.Connect("team.hopdeck.yaml", "nope"); err == nil {
		t.Fatal("an unknown tunnel was accepted")
	}
	if err := f.service.Disconnect("team.hopdeck.yaml", "orders-db"); err == nil || err.Error() != "the tunnel orders-db is not running" {
		t.Fatalf("disconnect of an idle tunnel: %v", err)
	}
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err != nil {
		t.Fatal(err)
	}
	f.waitState(t, "orders-db", tunnel.Connected)
	if err := f.service.Connect("team.hopdeck.yaml", "orders-db"); err == nil || err.Error() != "the tunnel orders-db is already connected" {
		t.Fatalf("second connect: %v", err)
	}
}
