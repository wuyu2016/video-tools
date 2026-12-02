//go:build windows

package proc

import (
	"os/exec"
	"testing"
)

func TestHideWindowSetsFlags(t *testing.T) {
	cmd := exec.Command("cmd", "/c", "echo", "hi")
	HideWindow(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("SysProcAttr not set")
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Error("HideWindow not set")
	}
	if cmd.SysProcAttr.CreationFlags&createNoWindow == 0 {
		t.Error("CREATE_NO_WINDOW not set")
	}
}
