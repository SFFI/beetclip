// Package plugin contains pure helpers for discovering and launching
// BeetClip search sidecars. UI dialogs stay in appcore/settings.
package plugin

import (
	"os"
	"path/filepath"
)

// FindBinary locates a sidecar executable under dir.
func FindBinary(dir, name string) string {
	if name == "" {
		return ""
	}
	candidates := []string{
		filepath.Join(dir, name+".exe"),
		filepath.Join(dir, name),
		filepath.Join(dir, "plugins", "bin", name+".exe"),
		filepath.Join(dir, "plugins", "bin", name),
		filepath.Join(dir, "plugins", "search", name+".exe"),
		filepath.Join(dir, "plugins", "search", name),
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

// Env only points plugins at the shared config directory; each plugin owns
// its own settings file under that directory.
func Env(configDir string) map[string]string {
	return map[string]string{"BEETCLIP_CONFIG_DIR": configDir}
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// DirExists reports whether p is an existing directory.
func DirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// FirstExistingDir returns the first existing directory, creating the first
// path if none exist.
func FirstExistingDir(paths ...string) string {
	for _, p := range paths {
		if DirExists(p) {
			return p
		}
	}
	if len(paths) > 0 {
		_ = os.MkdirAll(paths[0], 0o755)
		return paths[0]
	}
	return "."
}
