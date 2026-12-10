//go:build !windows

package formats

import "os/exec"

// hideWindow is a no-op outside Windows: there is no console window to flash.
func hideWindow(cmd *exec.Cmd) {}
