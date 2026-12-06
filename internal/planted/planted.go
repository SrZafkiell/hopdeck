// Package planted holds violations planted on purpose by a negative test of the Go
// tests. It is never merged.
package planted

import (
	// A package of the core built from the window framework: the architecture test must
	// refuse it.
	_ "github.com/wailsapp/wails/v3/pkg/events"
)

// Count adds one to n.
func Count(n int) int {
	return n + 1
}
