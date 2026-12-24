package appcore

import (
	"github.com/beetclip/beetclip/internal/dynlang"
	clipi18n "github.com/beetclip/beetclip/internal/i18n"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo/i18n"
)

// LanguageTags lists locales available at runtime (all candidate dirs + built-ins).
// Reads LangRev so ui.Dynamic re-renders after ReloadLanguages.
func (a *App) LanguageTags() []string {
	if a == nil {
		return clipi18n.AppTags()
	}
	if a.LangRev != nil {
		_ = a.LangRev.Get()
	}
	dirs := a.LangCandidates()
	if a.LangDir != "" {
		// Prefer the last successfully loaded dir first.
		dirs = append([]string{a.LangDir}, dirs...)
	}
	return clipi18n.AppTags(dirs...)
}

// ReloadLanguages reloads locale JSON from disk and re-registers the catalog.
func (a *App) ReloadLanguages() {
	if a == nil {
		return
	}
	cat, dir, err := dynlang.Load(a.LangCandidates(), "zh-Hans")
	if err != nil || cat == nil {
		a.SetStatus(locales.LangReloaded() + " (embedded)")
		// Still bump so the button list re-scans candidate dirs (e.g. new de.json).
		a.LangRev.Set(a.LangRev.Get() + 1)
		return
	}
	locales.Catalog = cat
	i18n.Register(cat)
	if dir != "" {
		a.LangDir = dir
	}
	a.LangRev.Set(a.LangRev.Get() + 1)
	a.SetStatus(locales.LangDir(a.LangDir))
}
