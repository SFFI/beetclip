//go:build windows

package appcore

import "github.com/egoist/mygo"

func openPath(p string) error {
	return mygo.Shell.OpenPath(p)
}
