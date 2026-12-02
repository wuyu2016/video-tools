//go:build windows

// Package proc configures child processes so console windows do not flash when
// a GUI (windowsgui) application launches ffmpeg/ffprobe.
package proc

import (
	"os/exec"
	"syscall"
)

// CREATE_NO_WINDOW: the child gets no console at all (better than HideWindow
// alone, which can briefly flash a window).
const createNoWindow = 0x08000000

// HideWindow prevents a console window from appearing for the child process.
func HideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
