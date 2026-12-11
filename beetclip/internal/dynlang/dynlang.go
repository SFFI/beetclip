// Package dynlang loads language JSON catalogs from disk at runtime so
// translators can edit locales/*.json without rebuilding the app.
package dynlang

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/i18n"
)

// DirCandidates returns locale directories to probe, highest priority first.
func DirCandidates(exePath, userData string) []string {
	var dirs []string
	if exePath != "" {
		dirs = append(dirs,
			filepath.Join(filepath.Dir(exePath), "locales"),
			filepath.Join(filepath.Dir(exePath), "..", "locales"),
		)
	}
	if userData != "" {
		dirs = append(dirs, filepath.Join(userData, "locales"))
	}
	return dirs
}

// HasCatalog reports whether dir contains at least one <tag>.json (not counting metadata-only).
func HasCatalog(dir string) bool {
	tags, _ := Tags(dir)
	return len(tags) > 0
}

// Tags lists BCP 47 tags from *.json files in dir (sorted).
func Tags(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var tags []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		tag := strings.TrimSuffix(name, ".json")
		if tag == "" || strings.HasPrefix(tag, ".") {
			continue
		}
		tags = append(tags, tag)
	}
	sort.Strings(tags)
	return tags, nil
}

// Load builds a catalog from the first candidate directory that has JSON files.
// Returns nil catalog if none found (caller keeps the embedded default).
func Load(dirs []string, source string) (*i18n.Catalog, string, error) {
	for _, dir := range dirs {
		if !HasCatalog(dir) {
			continue
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			abs = dir
		}
		cat, err := i18n.NewCatalog(os.DirFS(abs), source)
		if err != nil {
			continue
		}
		return cat, abs, nil
	}
	return nil, "", nil
}
