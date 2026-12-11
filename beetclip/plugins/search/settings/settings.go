// Package settings is the shared settings schema used by BeetClip search
// sidecars. Each plugin declares its own fields and stores values in its own
// config file; the host app only renders the dialog.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

// Field is one editable setting in a plugin's dialog.
type Field struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Type        string `json:"type"` // text | password | url | number
	Placeholder string `json:"placeholder,omitempty"`
	Default     string `json:"default,omitempty"`
	Secret      bool   `json:"secret,omitempty"`
}

// Schema is what the host renders as a modal settings form.
type Schema struct {
	Title  string  `json:"title"`
	Fields []Field `json:"fields"`
}

// ConfigDir returns the directory for plugin config files.
// Prefers BEETCLIP_CONFIG_DIR, then next to the executable, then cwd/config.
func ConfigDir() string {
	if d := strings.TrimSpace(os.Getenv("BEETCLIP_CONFIG_DIR")); d != "" {
		_ = os.MkdirAll(d, 0o755)
		return d
	}
	if exe, err := os.Executable(); err == nil {
		d := filepath.Join(filepath.Dir(exe), "config")
		_ = os.MkdirAll(d, 0o755)
		return d
	}
	d := filepath.Join("config")
	_ = os.MkdirAll(d, 0o755)
	return d
}

// Path for a named plugin's JSON config.
func Path(pluginName string) string {
	return filepath.Join(ConfigDir(), pluginName+".json")
}

// Load reads the plugin config, applying defaults for missing keys.
func Load(pluginName string, schema Schema) (map[string]string, error) {
	out := map[string]string{}
	for _, f := range schema.Fields {
		if f.Default != "" {
			out[f.Key] = f.Default
		}
	}
	data, err := os.ReadFile(Path(pluginName))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return out, nil
		}
		return out, err
	}
	var stored map[string]string
	if err := json.Unmarshal(data, &stored); err != nil {
		return out, err
	}
	for k, v := range stored {
		out[k] = v
	}
	return out, nil
}

// Save writes the full value map for a plugin.
func Save(pluginName string, values map[string]string) error {
	if values == nil {
		values = map[string]string{}
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(Path(pluginName), data, 0o600)
}
