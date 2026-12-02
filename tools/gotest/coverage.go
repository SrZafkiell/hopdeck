package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
)

// A block is one stretch of code of a coverage profile: how many statements it holds,
// and whether a test ran it.
type block struct {
	statements int
	ran        bool
}

// A share is the statements of a package, or of all packages, and how many of them ran.
type share struct {
	statements int
	ran        int
}

func (s share) percent() float64 {
	if s.statements == 0 {
		return 100
	}
	return 100 * float64(s.ran) / float64(s.statements)
}

// parse reads a coverage profile in the text form go test writes: a "mode:" line, then
// one line for each block, "file:start,end statements count". A block that several test
// runs report counts once, and ran when any of them ran it. It returns the statements
// of each package, by import path.
func parse(profile io.Reader) (map[string]share, error) {
	blocks := map[string]map[string]block{}
	lines := bufio.NewScanner(profile)
	lines.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	number := 0
	for lines.Scan() {
		number++
		line := strings.TrimSpace(lines.Text())
		if number == 1 {
			if !strings.HasPrefix(line, "mode: ") {
				return nil, errors.New("line 1 is not the mode line of a coverage profile")
			}
			continue
		}
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 3 {
			return nil, fmt.Errorf("line %d does not have three fields", number)
		}
		colon := strings.LastIndex(fields[0], ":")
		statements, errStatements := strconv.Atoi(fields[1])
		count, errCount := strconv.ParseUint(fields[2], 10, 64)
		if colon <= 0 || errStatements != nil || errCount != nil || statements < 0 {
			return nil, fmt.Errorf("line %d is not a block of a coverage profile", number)
		}
		pkg := path.Dir(fields[0][:colon])
		if blocks[pkg] == nil {
			blocks[pkg] = map[string]block{}
		}
		seen := blocks[pkg][fields[0]]
		blocks[pkg][fields[0]] = block{statements: statements, ran: seen.ran || count > 0}
	}
	if err := lines.Err(); err != nil {
		return nil, err
	}
	if number == 0 {
		return nil, errors.New("the coverage profile is empty")
	}
	shares := map[string]share{}
	for pkg, found := range blocks {
		var sum share
		for _, b := range found {
			sum.statements += b.statements
			if b.ran {
				sum.ran += b.statements
			}
		}
		shares[pkg] = sum
	}
	return shares, nil
}

// total adds the packages up.
func total(shares map[string]share) share {
	var sum share
	for _, s := range shares {
		sum.statements += s.statements
		sum.ran += s.ran
	}
	return sum
}

// table writes the packages in order, then the total, as a Markdown table.
func table(shares map[string]share) string {
	names := make([]string, 0, len(shares))
	for name := range shares {
		names = append(names, name)
	}
	sort.Strings(names)
	var out strings.Builder
	out.WriteString("| Package | Statements | Ran in the tests |\n|---|---:|---:|\n")
	for _, name := range names {
		fmt.Fprintf(&out, "| %s | %d | %.1f%% |\n", name, shares[name].statements, shares[name].percent())
	}
	sum := total(shares)
	fmt.Fprintf(&out, "| **Total** | %d | **%.1f%%** |\n", sum.statements, sum.percent())
	return out.String()
}

// below says whether the total is under the floor. The total counts as it is printed,
// to one decimal, so a total shown as 80.0% passes a floor of 80.
func below(sum share, floor float64) bool {
	return math.Round(sum.percent()*10)/10 < floor
}

// report prints the coverage of a profile as a table and adds it to the summary of a
// GitHub Actions job, which GitHub shows with the checks of a pull request. It returns
// an error when the total is below the floor; a floor of 0 asks for nothing.
func report(profilePath string, floor float64, out io.Writer, summaryPath string) error {
	// #nosec G304 -- the path is the one this program gave to go test.
	profile, err := os.Open(profilePath)
	if err != nil {
		return err
	}
	defer func() { _ = profile.Close() }()
	shares, err := parse(profile)
	if err != nil {
		return fmt.Errorf("%s: %w", profilePath, err)
	}
	text := table(shares)
	sum := total(shares)
	failed := below(sum, floor)
	verdict := ""
	if floor > 0 {
		verdict = fmt.Sprintf("The floor is %.1f%%.", floor)
		if failed {
			verdict = fmt.Sprintf("The total is below the floor of %.1f%%: add tests for what the change added.", floor)
		}
	}
	fmt.Fprint(out, "\n", text)
	if verdict != "" {
		fmt.Fprintln(out, "\n"+verdict)
	}
	if summaryPath != "" {
		// #nosec G304 G703 -- the path is the one GitHub Actions gives the job for its summary.
		summary, err := os.OpenFile(summaryPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, writeErr := fmt.Fprintf(summary, "### Coverage of the Go tests\n\n%s\n%s\n", text, verdict)
		if closeErr := summary.Close(); writeErr == nil {
			writeErr = closeErr
		}
		if writeErr != nil {
			return writeErr
		}
	}
	if failed {
		return fmt.Errorf("the tests ran %.1f%% of the statements, below the floor of %.1f%%", sum.percent(), floor)
	}
	return nil
}
