package main

import (
	"os/exec"
	"strings"
	"testing"
)

// windowFramework is the module path of the window framework. ADR 0003 keeps it out of
// the core: the packages under internal/ hold what Hopdeck does and import nothing from
// the framework, so the core is tested without a window and the framework can change
// under it.
const windowFramework = "github.com/wailsapp/"

// frameworkUsers reads the answer of
//
//	go list -test -f "{{.ImportPath}}{{range .Deps}} {{.}}{{end}}" <packages>
//
// which has one line per package: its import path, then everything it is built from.
// It returns one sentence for each package that is built from a package of the
// framework, directly or through another package.
func frameworkUsers(listing string) []string {
	var users []string
	told := map[string]bool{}
	for _, line := range strings.Split(listing, "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		for _, dependency := range fields[1:] {
			if strings.HasPrefix(dependency, windowFramework) {
				// A package is listed once more as it is built for its own tests.
				if user := fields[0] + " is built from " + dependency; !told[user] {
					told[user] = true
					users = append(users, user)
				}
				break
			}
		}
	}
	return users
}

func TestFrameworkUsers(t *testing.T) {
	listing := strings.Join([]string{
		"example.com/app/internal/deck errors fmt go.yaml.in/yaml/v3",
		"example.com/app/internal/window fmt " + windowFramework + "wails/v3/pkg/application os",
		"",
		"example.com/app/internal/deck [example.com/app/internal/deck.test] testing " + windowFramework + "wails/v3/pkg/events",
		"example.com/app/internal/deck [example.com/app/internal/deck.test] testing " + windowFramework + "wails/v3/pkg/events",
		"example.com/app/internal/alone",
	}, "\n")
	got := frameworkUsers(listing)
	want := []string{
		"example.com/app/internal/window is built from " + windowFramework + "wails/v3/pkg/application",
		"example.com/app/internal/deck is built from " + windowFramework + "wails/v3/pkg/events",
	}
	if len(got) != len(want) {
		t.Fatalf("got %d users, want %d: %q", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("user %d: got %q, want %q", i, got[i], want[i])
		}
	}
	if users := frameworkUsers("example.com/app/internal/deck errors fmt\n"); len(users) != 0 {
		t.Errorf("a package without the framework was reported: %q", users)
	}
}

// TestCoreImportsNoWindowFramework asks the go tool what the packages under internal/
// are built from, their tests included, and fails for each one that is built from the
// window framework.
func TestCoreImportsNoWindowFramework(t *testing.T) {
	format := "{{.ImportPath}}{{range .Deps}} {{.}}{{end}}"
	out, err := exec.Command("go", "list", "-test", "-f", format, "./internal/...").Output()
	if err != nil {
		t.Fatalf("go list could not read the packages under internal/: %v", err)
	}
	listing := string(out)
	if !strings.Contains(listing, "/internal/") {
		t.Fatalf("go list named no package under internal/: %q", listing)
	}
	for _, user := range frameworkUsers(listing) {
		t.Errorf("the core must not import the window framework (ADR 0003): %s", user)
	}
}
