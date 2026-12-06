package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// These tests never start the real test run: it would run these tests again, without
// end. A stand-in takes the place of the go command and writes the coverage profile the
// real one would leave.

// repository makes a folder that looks like the root of a repository.
func repository(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

// A call is what a stand-in was asked to run.
type call struct {
	dir       string
	env       []string
	name      string
	arguments []string
}

// standIn returns a starter that records what it is asked to run, writes the coverage
// profile go test would write, and returns the error given.
func standIn(calls *[]call, coverage string, result error) starter {
	return printing(calls, coverage, "", result)
}

// printing is standIn that also prints text, as the go command prints its output.
func printing(calls *[]call, coverage, text string, result error) starter {
	return func(dir string, env []string, out io.Writer, name string, arguments ...string) error {
		*calls = append(*calls, call{dir, env, name, arguments})
		if _, err := io.WriteString(out, text); err != nil {
			return err
		}
		if coverage != "" {
			if err := os.WriteFile(filepath.Join(dir, profile), []byte(coverage), 0o600); err != nil {
				return err
			}
		}
		return result
	}
}

func TestRunStartsTheTestsWithTheRaceDetectorAndCoverage(t *testing.T) {
	root := repository(t)
	var calls []call
	var out bytes.Buffer
	if err := run(nil, root, &out, "", standIn(&calls, sample, nil)); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 {
		t.Fatalf("the tests were started %d times", len(calls))
	}
	got := calls[0]
	if got.dir != root || got.name != "go" {
		t.Errorf("started %q in %q", got.name, got.dir)
	}
	want := []string{"test", "-race", "-covermode=atomic", "-coverprofile=coverage.out", "./..."}
	if !slices.Equal(got.arguments, want) {
		t.Errorf("the arguments are %q, want %q", got.arguments, want)
	}
	if !slices.Contains(got.env, "CGO_ENABLED=1") {
		t.Error("the race detector needs cgo, and CGO_ENABLED=1 is not in the environment")
	}
	if !strings.Contains(out.String(), "| **Total** | 10 | **90.0%** |") || !strings.Contains(out.String(), "The floor is 85.0%.") {
		t.Errorf("the coverage is not reported with the floor:\n%s", out.String())
	}
}

func TestRunFailsWhenTheCoverageIsBelowTheFloor(t *testing.T) {
	var calls []call
	var out bytes.Buffer
	err := run([]string{"-floor", "95"}, repository(t), &out, "", standIn(&calls, sample, nil))
	if err == nil || !strings.Contains(err.Error(), "below the floor of 95.0%") {
		t.Fatalf("got the error %v", err)
	}
	if err := run([]string{"-floor", "0"}, repository(t), &out, "", standIn(&calls, sample, nil)); err != nil {
		t.Errorf("a floor of 0 asks for nothing, and got %v", err)
	}
}

// exitError is a real error of a command that ran and failed: the go command, asked for
// something it does not know.
func exitError(t *testing.T) error {
	t.Helper()
	failure := exec.Command("go", "no-such-command").Run()
	var exit *exec.ExitError
	if !errors.As(failure, &exit) {
		t.Fatalf("the go command did not fail as expected: %v", failure)
	}
	return failure
}

func TestRunFailsWhenTheTestsFail(t *testing.T) {
	var calls []call
	var out bytes.Buffer
	printed := "--- FAIL: TestSomething (0.00s)\nFAIL\nFAIL\texample.com/app\t0.1s\n"
	err := run(nil, repository(t), &out, "", printing(&calls, sample, printed, exitError(t)))
	if err == nil || !strings.Contains(err.Error(), "the tests failed, or the code did not build") {
		t.Fatalf("got the error %v", err)
	}
	if strings.Contains(err.Error(), "C compiler") {
		t.Errorf("a failing test was blamed on the C compiler: %v", err)
	}
	if !strings.Contains(out.String(), "--- FAIL: TestSomething") {
		t.Errorf("the output of the go command was not passed on: %q", out.String())
	}
	if strings.Contains(out.String(), "Total") {
		t.Error("the coverage of a failed run was reported")
	}
}

func TestRunNamesTheCompilerWhenItIsMissing(t *testing.T) {
	for _, printed := range []string{
		"# runtime/cgo\ncgo: C compiler \"gcc\" not found: exec: \"gcc\": executable file not found in %PATH%\n",
		"go: -race requires cgo; enable cgo by setting CGO_ENABLED=1\n",
	} {
		var calls []call
		var out bytes.Buffer
		err := run(nil, repository(t), &out, "", printing(&calls, "", printed, exitError(t)))
		if err == nil || !strings.Contains(err.Error(), "the race detector needs a C compiler") {
			t.Errorf("%q: got the error %v", printed, err)
		}
	}
}

func TestTheCompilerIsFoundAcrossWrites(t *testing.T) {
	var out bytes.Buffer
	watch := &compilerWatch{out: &out}
	for _, part := range []string{"cgo: C com", "piler \"gcc\" not found\n"} {
		if _, err := io.WriteString(watch, part); err != nil {
			t.Fatal(err)
		}
	}
	if !watch.missing {
		t.Error("words cut in two by the writes were not found")
	}
	if out.String() != "cgo: C compiler \"gcc\" not found\n" {
		t.Errorf("the output was changed on its way: %q", out.String())
	}
	quiet := &compilerWatch{out: io.Discard}
	if _, err := io.WriteString(quiet, strings.Repeat("ok  \texample.com/app\n", 100)); err != nil {
		t.Fatal(err)
	}
	if quiet.missing {
		t.Error("ordinary output was taken for a missing compiler")
	}
}

func TestRunSaysWhenTheGoCommandCannotBeStarted(t *testing.T) {
	var calls []call
	var out bytes.Buffer
	err := run(nil, repository(t), &out, "", standIn(&calls, "", exec.ErrNotFound))
	if err == nil || !strings.Contains(err.Error(), "go test could not be started") {
		t.Fatalf("got the error %v", err)
	}
}

func TestRunRefusesWrongArgumentsAndAWrongFolder(t *testing.T) {
	for _, arguments := range [][]string{{"extra"}, {"-floor", "101"}, {"-floor", "-1"}, {"-floor", "high"}, {"-unknown"}} {
		var calls []call
		var out bytes.Buffer
		if err := run(arguments, repository(t), &out, "", standIn(&calls, sample, nil)); err == nil {
			t.Errorf("%v: ran without an error", arguments)
		}
		if len(calls) != 0 {
			t.Errorf("%v: the tests were started", arguments)
		}
	}
	var calls []call
	var out bytes.Buffer
	err := run(nil, t.TempDir(), &out, "", standIn(&calls, sample, nil))
	if err == nil || !strings.Contains(err.Error(), "root of the repository") || len(calls) != 0 {
		t.Errorf("outside a repository: error %v, %d starts", err, len(calls))
	}
}

func TestPlaceholderFillsOnlyAnEmptyFolder(t *testing.T) {
	root := t.TempDir()
	index := filepath.Join(root, "frontend", "dist", "index.html")
	if err := placeholder(root); err != nil {
		t.Fatal(err)
	}
	first, err := os.ReadFile(index)
	if err != nil || !strings.Contains(string(first), "placeholder") {
		t.Fatalf("no placeholder was written: %q (%v)", first, err)
	}
	// A folder that holds a build is left as it is.
	if err := os.WriteFile(index, []byte("a real build"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := placeholder(root); err != nil {
		t.Fatal(err)
	}
	if kept, _ := os.ReadFile(index); string(kept) != "a real build" {
		t.Errorf("the build was overwritten: %q", kept)
	}
	// An empty folder is filled.
	if err := os.Remove(index); err != nil {
		t.Fatal(err)
	}
	if err := placeholder(root); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(index); err != nil {
		t.Errorf("the empty folder was not filled: %v", err)
	}
}

func TestPlaceholderSaysWhenTheFolderCannotBeMade(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "frontend"), []byte("a file where the folder should be"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := placeholder(root); err == nil {
		t.Error("a file in the way of the folder was not an error")
	}
	var calls []call
	var out bytes.Buffer
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/app\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	err := run(nil, root, &out, "", standIn(&calls, sample, nil))
	if err == nil || !strings.Contains(err.Error(), "placeholder") || len(calls) != 0 {
		t.Errorf("error %v, %d starts", err, len(calls))
	}
}

func TestStartRunsACommandAndPassesItsOutputOn(t *testing.T) {
	var out bytes.Buffer
	if err := start(t.TempDir(), os.Environ(), &out, "go", "version"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(out.String(), "go version go") {
		t.Errorf("the output is %q", out.String())
	}
	var exit *exec.ExitError
	if err := start(t.TempDir(), os.Environ(), &out, "go", "no-such-command"); !errors.As(err, &exit) {
		t.Errorf("a command that fails gave %v", err)
	}
}
