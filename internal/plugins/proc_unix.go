//go:build !windows

package plugins

import "os/exec"

// hideWindow is a no-op where a child process does not open a console.
func hideWindow(cmd *exec.Cmd) {}
