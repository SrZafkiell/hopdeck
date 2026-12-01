// Command spike is the time-boxed prototype of step M04-01: it opens Session Manager port
// forwards from Go in four ways and measures them, so the ADR of step M04-02 can choose
// how Hopdeck runs the Session Manager data channel. It is not part of the app.
//
//	a  the session code of the Session Manager plugin, inside this process
//	b  a third-party client library, github.com/mmmorris1975/ssm-session-client, inside
//	   this process (build with -tags thirdparty)
//	c  the session-manager-plugin program, one process per tunnel (the fallback)
//	d  this program started again as a worker, one per tunnel, running the plugin's own
//	   entry point (one executable, one process per tunnel)
//
// Every run reads only the first packet the remote end sends (a MySQL server sends its
// greeting before any login), never logs in, ends every session it opened, and prints
// no account, instance, host, session ID, server version or token: its output can be
// pasted into a public report. The target comes from a local JSON file that stays out
// of the repository.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/ssm"
)

// target is the local JSON file of a run. Nothing in it is ever printed.
type target struct {
	Profile string `json:"profile"`
	Region  string `json:"region"`
	// Instance is the jump host's instance ID.
	Instance string `json:"instance"`
	// Host and Port are the remote end behind the jump host.
	Host string `json:"host"`
	Port int    `json:"port"`
}

const document = "AWS-StartPortForwardingSessionToRemoteHost"

// responseEnv names the environment variable through which a session's StartSession
// answer reaches the plugin, so its token never appears on a command line. The plugin
// reads it and removes it.
const responseEnv = "AWS_SSM_START_SESSION_RESPONSE_SPIKE"

// console is the real standard output. This program's own lines go through say, which
// redacts them and writes them at once: a line written that way reaches the console even
// when the process ends right after it, and the plugin's code ends processes with
// os.Exit.
var console = os.Stdout

// red redacts everything printed. It knows the target's values once the config file is
// read, and each session ID as soon as StartSession answers.
var red = &redactor{}

func say(format string, a ...any) {
	console.WriteString(red.clean(fmt.Sprintf(format, a...)))
}

func fail(err error) {
	say("FAILED: %v\n", err)
	os.Exit(1)
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-worker" {
		// Mode d's worker: the plugin's own entry point, with the plugin's arguments.
		os.Exit(runWorker(os.Args[2:]))
	}
	configPath := flag.String("config", "", "the local JSON file with profile, region, instance, host and port")
	mode := flag.String("mode", "d", "a (plugin code in this process), b (third-party client in this process), c (the plugin program) or d (this program as a worker)")
	two := flag.Bool("two", false, "modes c and d: open two tunnels at the same time")
	plugin := flag.String("plugin", "", "mode c: the session-manager-plugin program (default: next to this program)")
	flag.Parse()

	t, err := readTarget(*configPath)
	if err != nil {
		fail(err)
	}
	red = newRedactor(t)
	say("spike M04-01, mode %s, %s, this program %s\n", *mode, tunnelsWord(*two), sizeOf(""))

	switch *mode {
	case "a", "b":
		if *two {
			fail(errors.New("modes a and b open one tunnel: the first session that ends stops the process"))
		}
		if *mode == "a" {
			inProcess(t)
		} else {
			thirdParty(t)
		}
	case "c", "d":
		count := 1
		if *two {
			count = 2
		}
		launcher, err := launcherFor(*mode, *plugin)
		if err != nil {
			fail(err)
		}
		children(t, launcher, count)
	default:
		fail(fmt.Errorf("unknown mode %q", *mode))
	}
}

func tunnelsWord(two bool) string {
	if two {
		return "two tunnels"
	}
	return "one tunnel"
}

func readTarget(path string) (target, error) {
	var t target
	if path == "" {
		return t, errors.New("-config is required")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return t, err
	}
	if err := json.Unmarshal(data, &t); err != nil {
		return t, fmt.Errorf("the config file is not valid JSON: %w", err)
	}
	if t.Region == "" || t.Instance == "" || t.Host == "" || t.Port == 0 {
		return t, errors.New("the config file needs region, instance, host and port (profile is optional)")
	}
	return t, nil
}

func awsConfig(ctx context.Context, t target) (aws.Config, error) {
	options := []func(*config.LoadOptions) error{config.WithRegion(t.Region)}
	if t.Profile != "" {
		options = append(options, config.WithSharedConfigProfile(t.Profile))
	}
	cfg, err := config.LoadDefaultConfig(ctx, options...)
	if err != nil {
		return cfg, fmt.Errorf("the AWS profile cannot be loaded: %w", err)
	}
	return cfg, nil
}

// session is one opened Session Manager session.
type session struct {
	id       string
	response []byte // the StartSession answer as the plugin reads it; holds the token
	request  []byte // the StartSession request as the plugin reads it
	local    int
}

// startSession asks Systems Manager for a port forward to the target, on a local port
// that is free now.
func startSession(ctx context.Context, client *ssm.Client, t target) (session, error) {
	local, err := freePort()
	if err != nil {
		return session{}, err
	}
	parameters := map[string][]string{
		"host":            {t.Host},
		"portNumber":      {strconv.Itoa(t.Port)},
		"localPortNumber": {strconv.Itoa(local)},
	}
	out, err := client.StartSession(ctx, &ssm.StartSessionInput{
		Target:       aws.String(t.Instance),
		DocumentName: aws.String(document),
		Parameters:   parameters,
	})
	if err != nil {
		return session{}, fmt.Errorf("StartSession: %w", err)
	}
	if out.SessionId == nil || out.StreamUrl == nil || out.TokenValue == nil {
		return session{}, errors.New("StartSession answered without a session")
	}
	response, _ := json.Marshal(map[string]string{
		"SessionId":  *out.SessionId,
		"StreamUrl":  *out.StreamUrl,
		"TokenValue": *out.TokenValue,
	})
	request, _ := json.Marshal(map[string]any{
		"Target":       t.Instance,
		"DocumentName": document,
		"Parameters":   parameters,
	})
	return session{id: *out.SessionId, response: response, request: request, local: local}, nil
}

// pluginArgs are the arguments the plugin's entry point takes, the way the AWS CLI calls
// it, with the StartSession answer in an environment variable.
func pluginArgs(t target) []string {
	return []string{responseEnv, t.Region, "StartSession", t.Profile, "", endpoint(t.Region)}
}

// endpoint is the Systems Manager endpoint the plugin uses, as the AWS CLI passes it. It
// follows AWS_ENDPOINT_URL_SSM like the SDK does, so a test run can stay on this computer.
func endpoint(region string) string {
	if url := os.Getenv("AWS_ENDPOINT_URL_SSM"); url != "" {
		return url
	}
	return "https://ssm." + region + ".amazonaws.com"
}

func terminate(ctx context.Context, client *ssm.Client, id string) {
	if _, err := client.TerminateSession(ctx, &ssm.TerminateSessionInput{SessionId: aws.String(id)}); err != nil {
		say("TerminateSession failed (%v); the session ends with its idle timeout\n", err)
	}
}

// probe waits until the local port answers and reads the first packet of the remote
// end. It reports how long the port took and what it read, without the content.
func probe(local int, deadline time.Duration) (string, error) {
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(local))
	until := time.Now().Add(deadline)
	for {
		conn, err := net.DialTimeout("tcp", address, time.Second)
		if err == nil {
			defer conn.Close()
			conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			buffer := make([]byte, 512)
			n, err := conn.Read(buffer)
			if err != nil && n == 0 {
				return "", fmt.Errorf("the local port answered but the remote end sent nothing: %w", err)
			}
			// A MySQL greeting: 3 length bytes, the sequence 0, then protocol version 10.
			greeting := n > 4 && buffer[3] == 0 && buffer[4] == 10
			return fmt.Sprintf("%d bytes from the remote end, MySQL greeting: %v", n, greeting), nil
		}
		if time.Now().After(until) {
			return "", fmt.Errorf("the local port did not answer within %s", deadline)
		}
		time.Sleep(150 * time.Millisecond)
	}
}

// exposure reports whether the local port answers on an address of this computer other
// than the loopback one, which would share the tunnel with the network.
func exposure(local int) string {
	addresses, err := net.InterfaceAddrs()
	if err != nil {
		return "network addresses unknown"
	}
	for _, address := range addresses {
		ip, _, err := net.ParseCIDR(address.String())
		if err != nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(local)), time.Second)
		if err == nil {
			conn.Close()
			return "the port ALSO answers on a network address"
		}
	}
	return "the port answers on loopback only"
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port, nil
}

// sizeOf reports the size of a program file; "" is this program.
func sizeOf(path string) string {
	if path == "" {
		executable, err := os.Executable()
		if err != nil {
			return "size unknown"
		}
		path = executable
	}
	info, err := os.Stat(path)
	if err != nil {
		return "size unknown"
	}
	return fmt.Sprintf("%.1f MB", float64(info.Size())/1e6)
}

// exitText describes how a process ended.
func exitText(err error) string {
	var exit *exec.ExitError
	switch {
	case err == nil:
		return "exit code 0"
	case errors.As(err, &exit):
		return fmt.Sprintf("exit code %d", exit.ExitCode())
	default:
		return err.Error()
	}
}

// launcher starts the process that runs one session.
type launcher struct {
	name    string
	program string
	prefix  []string
}

func launcherFor(mode, plugin string) (launcher, error) {
	self, err := os.Executable()
	if err != nil {
		return launcher{}, err
	}
	if mode == "d" {
		if !pluginBuiltIn {
			return launcher{}, errors.New("this build has no plugin code: build without -tags noplugin for mode d")
		}
		return launcher{name: "worker (this program)", program: self, prefix: []string{"-worker"}}, nil
	}
	if plugin == "" {
		plugin = filepath.Join(filepath.Dir(self), "session-manager-plugin.exe")
	}
	if _, err := os.Stat(plugin); err != nil {
		return launcher{}, fmt.Errorf("mode c needs session-manager-plugin.exe next to this program or -plugin: %w", err)
	}
	return launcher{name: "session-manager-plugin " + sizeOf(plugin), program: plugin}, nil
}

// children opens count tunnels at the same time, each in a process of its own, probes
// them, then ends each session through the API and checks that its process ends too.
func children(t target, l launcher, count int) {
	ctx := context.Background()
	cfg, err := awsConfig(ctx, t)
	if err != nil {
		fail(err)
	}
	client := ssm.NewFromConfig(cfg)
	say("each tunnel runs in: %s\n", l.name)

	type tunnel struct {
		session
		cmd    *exec.Cmd
		output *safeBuffer
		done   chan error
		began  time.Time
	}
	tunnels := make([]*tunnel, count)
	var wg sync.WaitGroup
	for i := range tunnels {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			began := time.Now()
			s, err := startSession(ctx, client, t)
			if err != nil {
				say("tunnel %d: %v\n", i+1, err)
				return
			}
			red.add(s.id)
			output := &safeBuffer{}
			args := append(append([]string{}, l.prefix...), pluginArgs(t)...)
			args[len(l.prefix)+4] = string(s.request)
			cmd := exec.Command(l.program, args...)
			cmd.Env = append(os.Environ(), responseEnv+"="+string(s.response))
			cmd.Stdout, cmd.Stderr = output, output
			if err := cmd.Start(); err != nil {
				say("tunnel %d: the process did not start: %v\n", i+1, err)
				terminate(ctx, client, s.id)
				return
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			tunnels[i] = &tunnel{session: s, cmd: cmd, output: output, done: done, began: began}
		}(i)
	}
	wg.Wait()

	// The tunnels are probed at the same time, so the checks on one tunnel do not add to
	// the time measured for the other.
	type outcome struct {
		result  string
		err     error
		seconds float64
	}
	outcomes := make([]outcome, count)
	for i, tn := range tunnels {
		if tn == nil {
			continue
		}
		wg.Add(1)
		go func(i int, tn *tunnel) {
			defer wg.Done()
			result, err := probe(tn.local, 30*time.Second)
			outcomes[i] = outcome{result: result, err: err, seconds: time.Since(tn.began).Seconds()}
		}(i, tn)
	}
	wg.Wait()

	for i, tn := range tunnels {
		if tn == nil {
			continue
		}
		o := outcomes[i]
		if o.err != nil {
			say("tunnel %d: FAILED: %v\n", i+1, o.err)
			say("tunnel %d: process output:\n%s\n", i+1, indent(tn.output.String()))
			continue
		}
		say("tunnel %d: usable %.1f s after the StartSession request; %s; %s; its process: %s\n",
			i+1, o.seconds, o.result, exposure(tn.local), memoryOf(tn.cmd.Process.Pid))
	}
	if count == 2 && tunnels[0] != nil && tunnels[1] != nil {
		// Both still answer while both are open.
		for i, tn := range tunnels {
			if result, err := probe(tn.local, 5*time.Second); err == nil {
				say("tunnel %d again, with both open: %s\n", i+1, result)
			} else {
				say("tunnel %d again, with both open: FAILED: %v\n", i+1, err)
			}
		}
	}
	say("this program, the app: %s\n", memoryOf(os.Getpid()))

	for i, tn := range tunnels {
		if tn == nil {
			continue
		}
		ended := time.Now()
		terminate(ctx, client, tn.id)
		select {
		case err := <-tn.done:
			say("tunnel %d: TerminateSession sent; its process ended %.1f s later, %s\n", i+1, time.Since(ended).Seconds(), exitText(err))
		case <-time.After(20 * time.Second):
			tn.cmd.Process.Kill()
			say("tunnel %d: TerminateSession sent; its process was still running after 20 s and was killed\n", i+1)
		}
	}
	say("this program is still running after every session ended: yes\n")
}

// inProcess is mode a: one session with the plugin's code inside this process, while a
// heartbeat stands for the rest of the app.
func inProcess(t target) {
	if !pluginBuiltIn {
		fail(errors.New("this build has no plugin code: build without -tags noplugin for mode a"))
	}
	ctx := context.Background()
	cfg, err := awsConfig(ctx, t)
	if err != nil {
		fail(err)
	}
	client := ssm.NewFromConfig(cfg)
	began := time.Now()
	s, err := startSession(ctx, client, t)
	if err != nil {
		fail(err)
	}
	red.add(s.id)
	flush := capturePlugin()
	heartbeat()
	os.Setenv(responseEnv, string(s.response))
	args := pluginArgs(t)
	args[4] = string(s.request)
	go runPlugin(args, os.Stdout)
	survive(ctx, client, s.id, s.local, began, flush)
}

// survive probes the tunnel of a session that runs inside this process, ends the session
// through the API, and watches for 10 s whether this process, the app, outlives it.
func survive(ctx context.Context, client *ssm.Client, id string, local int, began time.Time, flush func()) {
	result, err := probe(local, 30*time.Second)
	if err != nil {
		say("tunnel: FAILED: %v\n", err)
	} else {
		say("tunnel: usable %.1f s after the StartSession request; %s; %s\n", time.Since(began).Seconds(), result, exposure(local))
	}
	say("this program, the app with the session inside: %s\n", memoryOf(os.Getpid()))
	say("sending TerminateSession; the app should keep running for 10 s\n")
	terminate(ctx, client, id)
	time.Sleep(10 * time.Second)
	flush()
	say("this program is still running 10 s after its session ended: yes\n")
}

// heartbeat stands for the rest of the app: it prints once a second while this process
// lives.
func heartbeat() {
	go func() {
		for second := 1; ; second++ {
			time.Sleep(time.Second)
			say("  app heartbeat %d s\n", second)
		}
	}()
}

// capturePlugin sends what the plugin's code prints inside this process (modes a and b)
// through the redactor, line by line, with a pipe in place of standard output and
// standard error. The function it returns waits until everything printed so far is
// shown. Lines the plugin prints right before it ends the process can be lost; this
// program's own lines cannot, because say writes them directly.
func capturePlugin() (flush func()) {
	reader, writer, err := os.Pipe()
	if err != nil {
		fail(err)
	}
	os.Stdout, os.Stderr = writer, writer
	done := make(chan struct{})
	go func() {
		defer close(done)
		pending := ""
		buffer := make([]byte, 4096)
		for {
			n, err := reader.Read(buffer)
			pending += string(buffer[:n])
			for {
				i := strings.IndexByte(pending, '\n')
				if i < 0 {
					break
				}
				if line := strings.TrimRight(pending[:i], "\r"); strings.TrimSpace(line) != "" {
					say("  plugin: %s\n", line)
				}
				pending = pending[i+1:]
			}
			if err != nil {
				if strings.TrimSpace(pending) != "" {
					say("  plugin: %s\n", pending)
				}
				return
			}
		}
	}()
	return func() {
		writer.Close()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	}
}

// redactor removes every identifying value of a run from text before it is printed: the
// target's values, each session ID as it is opened (a session ID carries the caller's
// name, an email for a single sign-on user), anything shaped like an email, and every
// run of 12 digits, the length of an AWS account ID.
type redactor struct {
	mu     sync.Mutex
	values []string
}

func newRedactor(t target) *redactor {
	return &redactor{values: []string{t.Instance, t.Host, t.Profile}}
}

func (r *redactor) add(value string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.values = append(r.values, value)
}

func (r *redactor) clean(text string) string {
	r.mu.Lock()
	values := append([]string(nil), r.values...)
	r.mu.Unlock()
	for _, value := range values {
		if value != "" {
			text = strings.ReplaceAll(text, value, "<redacted>")
		}
	}
	separator := func(c rune) bool { return c == ' ' || c == '\n' || c == '"' || c == ',' }
	for _, field := range strings.FieldsFunc(text, separator) {
		if strings.Contains(field, "@") {
			text = strings.ReplaceAll(text, field, "<redacted>")
		}
	}
	return redactDigits(text)
}

// redactDigits replaces every run of 12 digits, the length of an AWS account ID.
func redactDigits(text string) string {
	var b strings.Builder
	run := 0
	for i := 0; i < len(text); i++ {
		c := text[i]
		b.WriteByte(c)
		if c >= '0' && c <= '9' {
			run++
			if run == 12 {
				out := b.String()
				b.Reset()
				b.WriteString(out[:len(out)-12])
				b.WriteString("<account>")
				run = 0
			}
			continue
		}
		run = 0
	}
	return b.String()
}

func indent(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	for i, line := range lines {
		lines[i] = "    " + line
	}
	return strings.Join(lines, "\n")
}

// safeBuffer collects a process's output from two writers at once.
type safeBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *safeBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *safeBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}
