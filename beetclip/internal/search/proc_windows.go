//go:build windows

package search

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// hideConsole prevents a console window from flashing when starting sidecars
// from the GUI app (or when sidecars are console-subsystem binaries).
func hideConsole(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
