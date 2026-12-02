//go:build !windows

// Package proc configures child processes so console windows do not flash when
// a GUI application launches ffmpeg/ffprobe.
package proc

import "os/exec"

// HideWindow is a no-op on non-Windows platforms.
func HideWindow(cmd *exec.Cmd) {}
