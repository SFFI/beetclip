// Package configload reads BeetClip config.yaml at startup.
// Values override defaults and are written into the SQLite settings store
// so the rest of the app has a single source of truth.
package configload

import (
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// File is the on-disk config.yaml schema. Zero/empty fields are ignored.
type File struct {
	OpenAtLogin   *bool  `yaml:"open_at_login"`
	CloseAction   string `yaml:"close_action"` // ask | tray | quit
	Hotkey        string `yaml:"hotkey"`
	HistoryLimit  int    `yaml:"history_limit"`
	SearchBackend string `yaml:"search_backend"`
}

// Paths returns candidate config.yaml locations, highest priority first:
// next to the executable, then the user data directory.
func Paths(exePath, userData string) []string {
	var out []string
	if exePath != "" {
		dir := filepath.Dir(exePath)
		out = append(out, filepath.Join(dir, "config.yaml"), filepath.Join(dir, "config.yml"))
	}
	if userData != "" {
		out = append(out, filepath.Join(userData, "config.yaml"), filepath.Join(userData, "config.yml"))
	}
	return out
}

// Load reads the first existing config file. Returns nil if none found.
func Load(paths []string) (*File, string, error) {
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, p, err
		}
		var f File
		if err := yaml.Unmarshal(data, &f); err != nil {
			return nil, p, err
		}
		abs, _ := filepath.Abs(p)
		return &f, abs, nil
	}
	return nil, "", nil
}

// NormalizeCloseAction validates close_action.
func NormalizeCloseAction(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "ask", "":
		return "ask"
	case "tray", "minimize", "minimize_to_tray":
		return "tray"
	case "quit", "close", "exit":
		return "quit"
	default:
		return "ask"
	}
}
