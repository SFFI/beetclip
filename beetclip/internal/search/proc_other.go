//go:build !windows

package search

import "os/exec"

func hideConsole(cmd *exec.Cmd) {}
