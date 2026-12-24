package appcore

import (
	"context"
	"strings"

	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Theme identifiers persisted in settings.
const (
	SettingTheme = "ui_theme"

	ThemeDefault = "default" // follow system light/dark with built-in themes
	ThemeCNY     = "cny"     // New Year red, follows system light/dark
)

// NormalizeTheme maps unknown ids to default.
func NormalizeTheme(id string) string {
	switch strings.TrimSpace(strings.ToLower(id)) {
	case ThemeCNY, "newyear", "new-year", "spring":
		return ThemeCNY
	default:
		return ThemeDefault
	}
}

// CNY red ramp (design swatch, left → right):
//
//	#f8d4d4  #f5a8a8  #ef6b6b  #d94848  #b83232  #9a2828

// CNYThemeDark is the dark appearance of the New Year theme.
func CNYThemeDark() *ui.Theme {
	if cnyDark != nil {
		return cnyDark
	}
	t := ui.DarkTheme()
	t.Background = style.Hex("#1a1214")
	t.Surface = style.Hex("#2a1c1e")
	t.SurfaceHover = style.Hex("#352426")
	t.SurfacePressed = style.Hex("#402c2e")
	t.Border = style.Hex("#4a3436")
	t.BorderStrong = style.Hex("#6a484c")
	t.Text = style.Hex("#f8ecec")
	t.TextMuted = style.Hex("#c4a0a0")
	t.Accent = style.Hex("#d94848")
	t.AccentHover = style.Hex("#ef6b6b")
	t.AccentPressed = style.Hex("#b83232")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#8a5050")
	t.Danger = style.Hex("#c03030")
	t.Warning = style.Hex("#e8a040")
	t.Success = style.Hex("#3dbf6e")
	t.Selection = style.RGBA(217, 72, 72, 0.35)
	t.Focus = style.RGBA(239, 107, 107, 0.55)
	t.Inverse = style.Hex("#f8d4d4")
	t.InverseText = style.Hex("#5a2020")
	t.Scrollbar = style.RGBA(255, 255, 255, 0.28)
	cnyDark = t
	return cnyDark
}

// CNYThemeLight is the light appearance of the New Year theme.
func CNYThemeLight() *ui.Theme {
	if cnyLight != nil {
		return cnyLight
	}
	t := ui.LightTheme()
	t.Background = style.Hex("#fff7f7")
	t.Surface = style.Hex("#fdecec")
	t.SurfaceHover = style.Hex("#f8d4d4")
	t.SurfacePressed = style.Hex("#f5a8a8")
	t.Border = style.Hex("#f0c4c4")
	t.BorderStrong = style.Hex("#e09a9a")
	t.Text = style.Hex("#3a1818")
	t.TextMuted = style.Hex("#9a5555")
	t.Accent = style.Hex("#d94848")
	t.AccentHover = style.Hex("#c03030")
	t.AccentPressed = style.Hex("#9a2828")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#c49090")
	t.Danger = style.Hex("#b83232")
	t.Warning = style.Hex("#d97706")
	t.Success = style.Hex("#16a34a")
	t.Selection = style.RGBA(217, 72, 72, 0.22)
	t.Focus = style.RGBA(217, 72, 72, 0.45)
	t.Inverse = style.Hex("#5a2020")
	t.InverseText = style.Hex("#f8d4d4")
	t.Scrollbar = style.RGBA(0, 0, 0, 0.28)
	cnyLight = t
	return cnyLight
}

var (
	cnyDark  *ui.Theme
	cnyLight *ui.Theme
)

// ApplyThemeLocked applies the theme pair for id on the current window context.
// Must run on the UI thread (view render or window.Update).
//
//   - default: SetThemes(nil, nil) — system light/dark + built-in themes
//   - cny:     SetThemes(light, dark) — system light/dark + New Year red pair
func ApplyThemeLocked(id string) {
	c := ui.Current()
	switch NormalizeTheme(id) {
	case ThemeCNY:
		c.SetThemes(CNYThemeLight(), CNYThemeDark())
	default:
		c.SetThemes(nil, nil)
	}
}

// SetThemeID updates the signal, persists, and applies on the UI thread.
func (a *App) SetThemeID(id string) {
	id = NormalizeTheme(id)
	if a == nil {
		return
	}
	a.ThemeName.Set(id)
	if a.St != nil {
		_ = a.St.SetSetting(context.Background(), SettingTheme, id)
	}
	a.updateUI(func() {
		ApplyThemeLocked(id)
	})
	if id == ThemeCNY {
		a.SetStatus(locales.ThemeCNY())
	} else {
		a.SetStatus(locales.ThemeDefault())
	}
}
