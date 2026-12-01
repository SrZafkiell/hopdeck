//go:build !windows

package main

// memoryOf is measured on Windows only, where the spike runs.
func memoryOf(pid int) string {
	return "memory unknown"
}
