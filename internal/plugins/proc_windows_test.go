//go:build windows

package plugins

import (
	"os/exec"
	"testing"
)

// TestExecChildIsHidden guards the "no flashing console windows" rule: every
// out-of-process plugin must start without a window.
func TestExecChildIsHidden(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "exit 0")
	hideWindow(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.HideWindow {
		t.Fatal("SysProcAttr.HideWindow not set")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Fatalf("CREATE_NO_WINDOW missing, flags=%#x", cmd.SysProcAttr.CreationFlags)
	}
}
