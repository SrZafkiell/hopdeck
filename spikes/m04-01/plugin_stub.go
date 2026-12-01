//go:build noplugin

package main

import "io"

// pluginBuiltIn is false in a build without the plugin's code: only mode c runs, and the
// size of this build against the full one is what the plugin's code adds.
const pluginBuiltIn = false

func runWorker(args []string) int { return 1 }

func runPlugin(args []string, out io.Writer) {}
