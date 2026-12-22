package appcore

import (
	"github.com/beetclip/beetclip/internal/dynlang"
	clipi18n "github.com/beetclip/beetclip/internal/i18n"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo/i18n"
)

// LanguageTags lists locales available at runtime (disk override + built-ins).
func (a *App) LanguageTags() []string {
	return clipi18n.AppTags(a.LangDir)
}

// ReloadLanguages reloads locale JSON from disk and re-registers the catalog.
func (a *App) ReloadLanguages() {
	cat, dir, err := dynlang.Load(a.LangCandidates(), "zh-Hans")
	if err != nil || cat == nil {
		a.SetStatus(locales.LangReloaded() + " (embedded)")
		return
	}
	locales.Catalog = cat
	i18n.Register(cat)
	if dir != "" {
		a.LangDir = dir
	}
	a.SetStatus(locales.LangDir(a.LangDir))
}
