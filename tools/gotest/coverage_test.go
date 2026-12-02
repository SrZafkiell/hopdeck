package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sample is a coverage profile of three packages. One block is reported twice, as it is
// when the tests of two packages run the same code: first not run, then run.
const sample = `mode: atomic
example.com/app/main.go:10.2,12.16 3 1
example.com/app/main.go:14.2,14.20 1 0
example.com/app/internal/deck/parse.go:5.40,9.2 4 7
example.com/app/internal/deck/parse.go:11.2,13.3 2 0

example.com/app/internal/deck/parse.go:11.2,13.3 2 5
example.com/app/internal/ports/ports.go:3.1,4.2 0 0
`

func TestParseAddsUpEachPackage(t *testing.T) {
	shares, err := parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]share{
		"example.com/app":                {statements: 4, ran: 3},
		"example.com/app/internal/deck":  {statements: 6, ran: 6}, // the block reported twice counts once, and ran
		"example.com/app/internal/ports": {statements: 0, ran: 0},
	}
	if len(shares) != len(want) {
		t.Fatalf("got %d packages, want %d: %v", len(shares), len(want), shares)
	}
	for name, s := range want {
		if shares[name] != s {
			t.Errorf("%s: got %+v, want %+v", name, shares[name], s)
		}
	}
	if sum := total(shares); sum != (share{statements: 10, ran: 9}) {
		t.Errorf("total: got %+v", sum)
	}
}

func TestParseRefusesWhatIsNotAProfile(t *testing.T) {
	for name, text := range map[string]string{
		"empty":             "",
		"no mode line":      "example.com/app/main.go:10.2,12.16 3 1\n",
		"two fields":        "mode: set\nexample.com/app/main.go:10.2,12.16 3\n",
		"four fields":       "mode: set\nexample.com/app/main.go:10.2,12.16 3 1 1\n",
		"no file":           "mode: set\n:10.2,12.16 3 1\n",
		"no range":          "mode: set\nexample.com/app/main.go 3 1\n",
		"statements a word": "mode: set\nexample.com/app/main.go:10.2,12.16 three 1\n",
		"negative":          "mode: set\nexample.com/app/main.go:10.2,12.16 -3 1\n",
		"count a word":      "mode: set\nexample.com/app/main.go:10.2,12.16 3 once\n",
	} {
		if _, err := parse(strings.NewReader(text)); err == nil {
			t.Errorf("%s: parsed without an error", name)
		}
	}
}

func TestTableListsThePackagesInOrderAndTheTotal(t *testing.T) {
	shares, err := parse(strings.NewReader(sample))
	if err != nil {
		t.Fatal(err)
	}
	want := "| Package | Statements | Ran in the tests |\n|---|---:|---:|\n" +
		"| example.com/app | 4 | 75.0% |\n" +
		"| example.com/app/internal/deck | 6 | 100.0% |\n" +
		"| example.com/app/internal/ports | 0 | 100.0% |\n" +
		"| **Total** | 10 | **90.0%** |\n"
	if got := table(shares); got != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestBelowComparesTheTotalAsPrinted(t *testing.T) {
	for _, c := range []struct {
		sum   share
		floor float64
		below bool
	}{
		{share{statements: 10, ran: 9}, 90, false},
		{share{statements: 10, ran: 9}, 90.1, true},
		{share{statements: 10, ran: 9}, 0, false},
		{share{statements: 10000, ran: 7996}, 80, false}, // 79.96% is printed as 80.0%
		{share{statements: 10000, ran: 7994}, 80, true},  // 79.94% is printed as 79.9%
		{share{}, 100, false},                            // nothing to run is nothing missed
	} {
		if got := below(c.sum, c.floor); got != c.below {
			t.Errorf("%+v with a floor of %v: got %v", c.sum, c.floor, got)
		}
	}
}

// written puts a coverage profile into a new folder and returns its path.
func written(t *testing.T, text string) string {
	t.Helper()
	name := filepath.Join(t.TempDir(), "coverage.out")
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestReportPrintsTheTableAndAddsItToTheSummary(t *testing.T) {
	summary := filepath.Join(t.TempDir(), "summary.md")
	if err := os.WriteFile(summary, []byte("Earlier text.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := report(written(t, sample), 90, &out, summary); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"| **Total** | 10 | **90.0%** |", "The floor is 90.0%."} {
		if !strings.Contains(out.String(), text) {
			t.Errorf("the output lacks %q:\n%s", text, out.String())
		}
	}
	added, err := os.ReadFile(summary)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Earlier text.\n", "### Coverage of the Go tests", "| **Total** | 10 | **90.0%** |"} {
		if !strings.Contains(string(added), text) {
			t.Errorf("the summary lacks %q:\n%s", text, added)
		}
	}
}

func TestReportFailsBelowTheFloor(t *testing.T) {
	summary := filepath.Join(t.TempDir(), "summary.md")
	var out bytes.Buffer
	err := report(written(t, sample), 95, &out, summary)
	if err == nil || !strings.Contains(err.Error(), "90.0% of the statements, below the floor of 95.0%") {
		t.Fatalf("got the error %v", err)
	}
	added, readErr := os.ReadFile(summary)
	if readErr != nil || !strings.Contains(string(added), "below the floor of 95.0%") {
		t.Errorf("the summary does not say why the job failed: %q (%v)", added, readErr)
	}
}

func TestReportWithoutAFloorAsksForNothing(t *testing.T) {
	var out bytes.Buffer
	if err := report(written(t, "mode: set\nexample.com/app/main.go:1.1,2.2 5 0\n"), 0, &out, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "floor") {
		t.Errorf("a floor is named without one being set:\n%s", out.String())
	}
}

func TestReportRefusesAProfileItCannotRead(t *testing.T) {
	var out bytes.Buffer
	if err := report(filepath.Join(t.TempDir(), "missing.out"), 0, &out, ""); err == nil {
		t.Error("a missing profile was reported without an error")
	}
	if err := report(written(t, "not a profile\n"), 0, &out, ""); err == nil {
		t.Error("a file that is no profile was reported without an error")
	}
	if err := report(written(t, sample), 0, &out, filepath.Join(t.TempDir(), "no", "such", "folder", "summary.md")); err == nil {
		t.Error("a summary that cannot be written was not an error")
	}
}
