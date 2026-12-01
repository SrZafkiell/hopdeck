//go:build !noplugin

package main

import (
	"io"
	"os"

	plugin "github.com/aws/session-manager-plugin/src/sessionmanagerplugin/session"
	// Registers the port forwarding session type, as the plugin program does.
	_ "github.com/aws/session-manager-plugin/src/sessionmanagerplugin/session/portsession"
)

// pluginBuiltIn tells whether this build carries the plugin's session code, which modes a
// and d need.
const pluginBuiltIn = true

// runWorker is mode d's worker: the Session Manager plugin's own entry point, called with
// the arguments the AWS CLI gives the plugin program. The plugin's code ends this process
// itself when its session ends.
func runWorker(args []string) int {
	plugin.ValidateInputAndStartSession(append([]string{"session-manager-plugin"}, args...), os.Stdout)
	return 0
}

// runPlugin is mode a: the same entry point, inside this process.
func runPlugin(args []string, out io.Writer) {
	plugin.ValidateInputAndStartSession(append([]string{"session-manager-plugin"}, args...), out)
}
