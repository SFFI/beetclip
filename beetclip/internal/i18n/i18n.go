// Package i18n holds language discovery/reload helpers. Message catalogs
// remain in the locales package.
package i18n

import (
	"github.com/beetclip/beetclip/internal/dynlang"
	"github.com/egoist/mygo"
)

// Tags lists locales available at runtime (disk override + built-ins).
// appLangs comes from mygo.App.Languages(); langDir may be empty.
func Tags(appLangs []string, langDir string) []string {
	seen := map[string]bool{}
	var tags []string
	add := func(t string) {
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		tags = append(tags, t)
	}
	for _, t := range appLangs {
		add(t)
	}
	if langDir != "" {
		if disk, err := dynlang.Tags(langDir); err == nil {
			for _, t := range disk {
				add(t)
			}
		}
	}
	// Always offer the two shipped languages even if App.Languages is empty.
	add("zh-Hans")
	add("en")
	return tags
}

// AppTags merges MyGo languages with disk override under langDir.
func AppTags(langDir string) []string {
	return Tags(mygo.App.Languages(), langDir)
}

// Load reads locale JSON from candidates (preferred first).
// Returns catalog, selected directory, and error.
func Load(candidates []string, fallback string) (cat any, dir string, err error) {
	return dynlang.Load(candidates, fallback)
}
