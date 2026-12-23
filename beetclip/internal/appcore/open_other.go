//go:build !windows

package appcore

import "os/exec"

func openPath(p string) error {
	return exec.Command("xdg-open", p).Start()
}
