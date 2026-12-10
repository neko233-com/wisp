//go:build windows

package formats

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps the transcode off the desktop, the same rule every
// child process in Wisp follows.
const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
