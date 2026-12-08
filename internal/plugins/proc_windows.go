//go:build windows

package plugins

import (
	"os/exec"
	"syscall"
)

// createNoWindow keeps a child process off the desktop: no console window
// flashes when Wisp starts an out-of-process plugin, a converter or a shell.
const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
