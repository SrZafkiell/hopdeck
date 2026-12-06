// Command gotest runs the Go tests of Hopdeck the one way they are run everywhere: on a
// developer's computer through `task test`, and in CI on Windows and on Linux.
//
//	go run ./tools/gotest
//
// It runs every package with the race detector and with coverage, prints the coverage of
// each package, and fails when a test fails or when the total coverage is below the
// floor. In a GitHub Actions run the coverage table is added to the summary of the job.
//
// Run it from the root of the repository. The race detector needs a C compiler.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

const (
	// coverageFloor is the share of statements the tests must run, in percent. It was
	// set a little under what the tests ran when it was introduced (89.1), and is raised
	// as the tests grow. It is never lowered to let a change through.
	coverageFloor = 85.0
	// embedded is the folder the executable embeds: the built front end. The Go code
	// does not compile without it, and the tests need nothing a build puts there.
	embedded = "frontend/dist"
	// profile is the file go test writes the coverage to, in the root of the repository.
	profile = "coverage.out"
)

// testArguments are the arguments of the go command. The race detector is built with
// cgo, and atomic is the coverage mode that is safe together with it.
var testArguments = []string{"test", "-race", "-covermode=atomic", "-coverprofile=" + profile, "./..."}

// compilerMissing are the words the go command prints when the race detector cannot be
// built because cgo has no C compiler.
var compilerMissing = [][]byte{[]byte("C compiler"), []byte("requires cgo")}

// A compilerWatch passes on what the go command prints, and remembers whether it said
// that the C compiler is missing. It keeps the end of each write, so words cut in two
// by the writes are still found.
type compilerWatch struct {
	out     io.Writer
	tail    []byte
	missing bool
}

func (w *compilerWatch) Write(p []byte) (int, error) {
	seen := append(append([]byte(nil), w.tail...), p...)
	for _, words := range compilerMissing {
		if bytes.Contains(seen, words) {
			w.missing = true
		}
	}
	if keep := 32; len(seen) > keep {
		seen = seen[len(seen)-keep:]
	}
	w.tail = seen
	return w.out.Write(p)
}

// A starter runs one command in a folder, with the environment given, and sends what the
// command prints to out.
type starter func(dir string, env []string, out io.Writer, name string, arguments ...string) error

// start is the starter that really runs the command.
func start(dir string, env []string, out io.Writer, name string, arguments ...string) error {
	// #nosec G204 -- the command is the go tool with the fixed arguments of this file.
	command := exec.Command(name, arguments...)
	command.Dir, command.Env = dir, env
	command.Stdout, command.Stderr = out, out
	return command.Run()
}

// placeholder makes sure the embedded folder holds a file, so the code compiles on a
// checkout where the front end was never built. A folder with files is left alone.
func placeholder(root string) error {
	folder := filepath.Join(root, filepath.FromSlash(embedded))
	entries, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if len(entries) > 0 {
		return nil
	}
	if err := os.MkdirAll(folder, 0o750); err != nil {
		return err
	}
	text := "<!doctype html>\n<title>Hopdeck</title>\n<p>A placeholder for the tests. A build of the front end replaces it.</p>\n"
	return os.WriteFile(filepath.Join(folder, "index.html"), []byte(text), 0o600)
}

// run does the work of the command in the folder root, and returns what went wrong.
func run(arguments []string, root string, out io.Writer, summaryPath string, start starter) error {
	flags := flag.NewFlagSet("gotest", flag.ContinueOnError)
	flags.SetOutput(out)
	floor := flags.Float64("floor", coverageFloor, "fail when the tests run less than this share of the statements, in percent")
	if err := flags.Parse(arguments); err != nil {
		return err
	}
	if flags.NArg() != 0 || *floor < 0 || *floor > 100 {
		return errors.New("usage: go run ./tools/gotest [-floor 0..100]")
	}
	if _, err := os.Stat(filepath.Join(root, "go.mod")); err != nil {
		return errors.New("run this from the root of the repository, where go.mod is")
	}
	if err := placeholder(root); err != nil {
		return fmt.Errorf("the placeholder for %s cannot be written: %w", embedded, err)
	}
	watch := &compilerWatch{out: out}
	if err := start(root, append(os.Environ(), "CGO_ENABLED=1"), watch, "go", testArguments...); err != nil {
		var exit *exec.ExitError
		switch {
		case errors.As(err, &exit) && watch.missing:
			return errors.New("the tests could not be built: the race detector needs a C compiler " +
				"(see \"Development setup\" in CONTRIBUTING.md)")
		case errors.As(err, &exit):
			return errors.New("the tests failed, or the code did not build: the output above says where")
		}
		return fmt.Errorf("go test could not be started: %w", err)
	}
	return report(filepath.Join(root, profile), *floor, out, summaryPath)
}

func main() {
	root, err := os.Getwd()
	if err == nil {
		err = run(os.Args[1:], root, os.Stdout, os.Getenv("GITHUB_STEP_SUMMARY"), start)
	}
	if err != nil {
		if !errors.Is(err, flag.ErrHelp) {
			fmt.Fprintln(os.Stderr, "gotest:", err)
		}
		os.Exit(1)
	}
}
