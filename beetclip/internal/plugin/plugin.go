package plugin

import (
	"os"
	"path/filepath"
	"strings"
)

// FindBinary locates a sidecar executable under dir.
// Order: imported inventory (pluginsRoot = dir or parent), then legacy candidates.
func FindBinary(dir, name string) string {
	if name == "" {
		return ""
	}
	// Imported plugins: dir is often {UserData}/plugins/search or {UserData}/plugins.
	if p := findImported(dir, name); p != "" {
		return p
	}
	candidates := []string{
		filepath.Join(dir, name+".exe"),
		filepath.Join(dir, name),
		filepath.Join(dir, "plugins", "bin", name+".exe"),
		filepath.Join(dir, "plugins", "bin", name),
		filepath.Join(dir, "plugins", "search", name+".exe"),
		filepath.Join(dir, "plugins", "search", name),
		filepath.Join(dir, "search", name+".exe"),
		filepath.Join(dir, "search", name),
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

func findImported(dir, name string) string {
	// Try inventory at dir and at parent (plugins root).
	roots := []string{dir, filepath.Dir(dir)}
	for _, root := range roots {
		inv, err := LoadInventory(root)
		if err != nil || inv == nil {
			continue
		}
		rec, ok := inv.Get(name)
		if !ok {
			continue
		}
		p := filepath.Join(rec.Dir, filepath.FromSlash(rec.EntryRel))
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// ListImported returns imported plugins visible under pluginsRoot.
func ListImported(pluginsRoot string) []InstalledPlugin {
	inv, err := LoadInventory(pluginsRoot)
	if err != nil || inv == nil {
		return nil
	}
	return inv.Plugins
}

// ImportedIDs returns set of imported plugin ids under pluginsRoot.
func ImportedIDs(pluginsRoot string) map[string]bool {
	out := map[string]bool{}
	for _, p := range ListImported(pluginsRoot) {
		out[p.ID] = true
	}
	return out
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

// Env only points plugins at the shared config directory; each plugin owns
// its own settings file under that directory.
func Env(configDir string) map[string]string {
	return map[string]string{"BEETCLIP_CONFIG_DIR": configDir}
}

// PluginsRootFromSearchDir maps a search plugin dir to plugins root that
// holds imported.json.
func PluginsRootFromSearchDir(searchDir string) string {
	// If .../plugins/search → .../plugins
	if filepath.Base(searchDir) == "search" {
		return filepath.Dir(searchDir)
	}
	// If .../plugins → itself
	if filepath.Base(searchDir) == "plugins" {
		return searchDir
	}
	return filepath.Dir(searchDir)
}

// LooksLikeImported reports whether name is managed by imported.json under root.
func LooksLikeImported(root, name string) bool {
	if name == "" {
		return false
	}
	inv, err := LoadInventory(root)
	if err != nil || inv == nil {
		return false
	}
	_, ok := inv.Get(name)
	return ok
}

// NormalizeID trims and lowercases a candidate id for comparisons.
func NormalizeID(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
