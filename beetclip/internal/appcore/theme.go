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

	ThemeStar      = "star"      // 满天星紫 — app default
	ThemeDefault   = "default"   // follow system light/dark
	ThemeCNY       = "cny"       // New Year red
	ThemeSpring    = "spring"    // 初春 green
	ThemePorcelain = "porcelain" // 青花瓷 blue
	ThemeLotus     = "lotus"     // 藕荷 purple
	ThemeGold      = "gold"      // 金黄 gold
	ThemeRose      = "rose"      // 粉红
	ThemeJade      = "jade"      // 翠绿
	ThemeIndigo    = "indigo"    // 靛蓝
)

// SwatchColor is the header dot color for each theme id.
func SwatchColor(id string) string {
	switch NormalizeTheme(id) {
	case ThemeStar:
		return "#7c8cf0"
	case ThemeCNY:
		return "#d94848"
	case ThemeSpring:
		return "#7cb342"
	case ThemePorcelain:
		return "#1e88e5"
	case ThemeLotus:
		return "#9c27b0"
	case ThemeGold:
		return "#f9a825"
	case ThemeRose:
		return "#ec4899"
	case ThemeJade:
		return "#22c55e"
	case ThemeIndigo:
		return "#4c6ef5"
	default:
		return "#9ca3af"
	}
}

// ThemeLabelFor returns the display name for a theme id.
func ThemeLabelFor(id string) string {
	switch NormalizeTheme(id) {
	case ThemeStar:
		return locales.ThemeStar()
	case ThemeCNY:
		return locales.ThemeCNY()
	case ThemeSpring:
		return locales.ThemeSpring()
	case ThemePorcelain:
		return locales.ThemePorcelain()
	case ThemeLotus:
		return locales.ThemeLotus()
	case ThemeGold:
		return locales.ThemeGold()
	case ThemeRose:
		return locales.ThemeRose()
	case ThemeJade:
		return locales.ThemeJade()
	case ThemeIndigo:
		return locales.ThemeIndigo()
	default:
		return locales.ThemeDefault()
	}
}

// AllThemeIDs lists selectable themes; star is first (default).
func AllThemeIDs() []string {
	return []string{
		ThemeStar,
		ThemeDefault,
		ThemeCNY,
		ThemeSpring,
		ThemePorcelain,
		ThemeLotus,
		ThemeGold,
		ThemeRose,
		ThemeJade,
		ThemeIndigo,
	}
}

// NormalizeTheme maps ids/aliases; empty and unknown → 满天星紫 (star).
// Explicit "default" still means follow-system.
func NormalizeTheme(id string) string {
	switch strings.TrimSpace(strings.ToLower(id)) {
	case "", ThemeStar, "manti", "baby-breath", "满天星紫", "满天星":
		return ThemeStar
	case ThemeDefault, "system":
		return ThemeDefault
	case ThemeCNY, "newyear", "new-year", "spring-festival":
		return ThemeCNY
	case ThemeSpring, "chun", "early-spring", "初春":
		return ThemeSpring
	case ThemePorcelain, "qinghua", "blue-porcelain", "青花瓷":
		return ThemePorcelain
	case ThemeLotus, "ouhe", "lotus-root", "藕荷":
		return ThemeLotus
	case ThemeGold, "jin", "yellow", "gold-yellow", "金":
		return ThemeGold
	case ThemeRose, "pink", "fense", "粉红":
		return ThemeRose
	case ThemeJade, "green", "cuilv", "翠绿":
		return ThemeJade
	case ThemeIndigo, "dianlan", "靛蓝":
		return ThemeIndigo
	default:
		return ThemeStar
	}
}

// --- color ramps (design swatches, light → dark) ---

// 初春 green
// #d4edc8 #b8d9a8 #9cc98a #8bb86e #7a9e5a #5f7f48
func springLight() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#f4faf2")
	t.Surface = style.Hex("#e8f5e4")
	t.SurfaceHover = style.Hex("#d4edc8")
	t.SurfacePressed = style.Hex("#b8d9a8")
	t.Border = style.Hex("#c5dfb8")
	t.BorderStrong = style.Hex("#9cc98a")
	t.Text = style.Hex("#1f2e1a")
	t.TextMuted = style.Hex("#5f7f48")
	t.Accent = style.Hex("#5a9e4f")
	t.AccentHover = style.Hex("#6bb35e")
	t.AccentPressed = style.Hex("#4a8a40")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#9cc98a")
	t.Danger = style.Hex("#c62828")
	t.Warning = style.Hex("#ef6c00")
	t.Success = style.Hex("#2e7d32")
	t.Selection = style.RGBA(90, 158, 79, 0.25)
	t.Focus = style.RGBA(90, 158, 79, 0.45)
	t.Inverse = style.Hex("#1f2e1a")
	t.InverseText = style.Hex("#e8f5e4")
	return t
}

func springDark() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#121a10")
	t.Surface = style.Hex("#1e2c1a")
	t.SurfaceHover = style.Hex("#2a3d24")
	t.SurfacePressed = style.Hex("#354a2d")
	t.Border = style.Hex("#3a4f34")
	t.BorderStrong = style.Hex("#5f7f48")
	t.Text = style.Hex("#e8f2e4")
	t.TextMuted = style.Hex("#9bb88e")
	t.Accent = style.Hex("#81c784")
	t.AccentHover = style.Hex("#a5d6a7")
	t.AccentPressed = style.Hex("#66bb6a")
	t.AccentText = style.Hex("#102010")
	t.InactiveAccent = style.Hex("#5f7f48")
	t.Danger = style.Hex("#ef5350")
	t.Warning = style.Hex("#ffb74d")
	t.Success = style.Hex("#66bb6a")
	t.Selection = style.RGBA(129, 199, 132, 0.3)
	t.Focus = style.RGBA(129, 199, 132, 0.5)
	t.Inverse = style.Hex("#e8f2e4")
	t.InverseText = style.Hex("#1f2e1a")
	return t
}

// 青花瓷 blue
// #b2ebf2 #80deea #4dd0e1 #26c6da #00acc1 #00838f
func porcelainLight() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#f3fafc")
	t.Surface = style.Hex("#e3f4f8")
	t.SurfaceHover = style.Hex("#c9ebf3")
	t.SurfacePressed = style.Hex("#a8e0ee")
	t.Border = style.Hex("#b2ebf2")
	t.BorderStrong = style.Hex("#4dd0e1")
	t.Text = style.Hex("#0d2a33")
	t.TextMuted = style.Hex("#00838f")
	t.Accent = style.Hex("#0288d1")
	t.AccentHover = style.Hex("#039be5")
	t.AccentPressed = style.Hex("#01579b")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#4dd0e1")
	t.Danger = style.Hex("#c62828")
	t.Warning = style.Hex("#ef6c00")
	t.Success = style.Hex("#00897b")
	t.Selection = style.RGBA(2, 136, 209, 0.22)
	t.Focus = style.RGBA(2, 136, 209, 0.45)
	t.Inverse = style.Hex("#0d2a33")
	t.InverseText = style.Hex("#e3f4f8")
	return t
}

func porcelainDark() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#0c1b22")
	t.Surface = style.Hex("#14262e")
	t.SurfaceHover = style.Hex("#1c333d")
	t.SurfacePressed = style.Hex("#243f4b")
	t.Border = style.Hex("#2a4652")
	t.BorderStrong = style.Hex("#00838f")
	t.Text = style.Hex("#e0f4fa")
	t.TextMuted = style.Hex("#80cbc4")
	t.Accent = style.Hex("#29b6f6")
	t.AccentHover = style.Hex("#4fc3f7")
	t.AccentPressed = style.Hex("#0288d1")
	t.AccentText = style.Hex("#04141c")
	t.InactiveAccent = style.Hex("#00838f")
	t.Danger = style.Hex("#ef5350")
	t.Warning = style.Hex("#ffb74d")
	t.Success = style.Hex("#26c6da")
	t.Selection = style.RGBA(41, 182, 246, 0.3)
	t.Focus = style.RGBA(41, 182, 246, 0.5)
	t.Inverse = style.Hex("#e0f4fa")
	t.InverseText = style.Hex("#0c1b22")
	return t
}

// 藕荷 purple
// #f3e5f5 #e1bee7 #ce93d8 #ba68c8 #ab47bc #8e24aa
func lotusLight() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#fbf5fc")
	t.Surface = style.Hex("#f3e5f5")
	t.SurfaceHover = style.Hex("#e1bee7")
	t.SurfacePressed = style.Hex("#ce93d8")
	t.Border = style.Hex("#e1bee7")
	t.BorderStrong = style.Hex("#ba68c8")
	t.Text = style.Hex("#2a1030")
	t.TextMuted = style.Hex("#7b1fa2")
	t.Accent = style.Hex("#8e24aa")
	t.AccentHover = style.Hex("#9c27b0")
	t.AccentPressed = style.Hex("#6a1b9a")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#ce93d8")
	t.Danger = style.Hex("#c62828")
	t.Warning = style.Hex("#ef6c00")
	t.Success = style.Hex("#2e7d32")
	t.Selection = style.RGBA(142, 36, 170, 0.22)
	t.Focus = style.RGBA(142, 36, 170, 0.45)
	t.Inverse = style.Hex("#2a1030")
	t.InverseText = style.Hex("#f3e5f5")
	return t
}

func lotusDark() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#1a1020")
	t.Surface = style.Hex("#2a1a32")
	t.SurfaceHover = style.Hex("#3a2440")
	t.SurfacePressed = style.Hex("#4a2e50")
	t.Border = style.Hex("#4a3055")
	t.BorderStrong = style.Hex("#ab47bc")
	t.Text = style.Hex("#f3e5f5")
	t.TextMuted = style.Hex("#ce93d8")
	t.Accent = style.Hex("#ba68c8")
	t.AccentHover = style.Hex("#ce93d8")
	t.AccentPressed = style.Hex("#8e24aa")
	t.AccentText = style.Hex("#1a1020")
	t.InactiveAccent = style.Hex("#7b1fa2")
	t.Danger = style.Hex("#ef5350")
	t.Warning = style.Hex("#ffb74d")
	t.Success = style.Hex("#66bb6a")
	t.Selection = style.RGBA(186, 104, 200, 0.3)
	t.Focus = style.RGBA(186, 104, 200, 0.5)
	t.Inverse = style.Hex("#f3e5f5")
	t.InverseText = style.Hex("#1a1020")
	return t
}

// 金黄 gold
// #fff59d #ffee58 #ffd54f #ffca28 #ffb300 #ff8f00
func goldLight() *ui.Theme {
	t := ui.LightTheme()
	t.Background = style.Hex("#fffdf5")
	t.Surface = style.Hex("#fff8e1")
	t.SurfaceHover = style.Hex("#ffecb3")
	t.SurfacePressed = style.Hex("#ffe082")
	t.Border = style.Hex("#ffe082")
	t.BorderStrong = style.Hex("#ffd54f")
	t.Text = style.Hex("#3e2c00")
	t.TextMuted = style.Hex("#b26a00")
	t.Accent = style.Hex("#f9a825")
	t.AccentHover = style.Hex("#fbc02d")
	t.AccentPressed = style.Hex("#f57f17")
	t.AccentText = style.Hex("#1a1200")
	t.InactiveAccent = style.Hex("#ffd54f")
	t.Danger = style.Hex("#c62828")
	t.Warning = style.Hex("#ef6c00")
	t.Success = style.Hex("#2e7d32")
	t.Selection = style.RGBA(249, 168, 37, 0.28)
	t.Focus = style.RGBA(249, 168, 37, 0.5)
	t.Inverse = style.Hex("#3e2c00")
	t.InverseText = style.Hex("#fff8e1")
	return t
}

func goldDark() *ui.Theme {
	t := ui.DarkTheme()
	t.Background = style.Hex("#1c1608")
	t.Surface = style.Hex("#2c2210")
	t.SurfaceHover = style.Hex("#3d3018")
	t.SurfacePressed = style.Hex("#4e3c20")
	t.Border = style.Hex("#5a4528")
	t.BorderStrong = style.Hex("#ff8f00")
	t.Text = style.Hex("#fff8e1")
	t.TextMuted = style.Hex("#ffe082")
	t.Accent = style.Hex("#ffca28")
	t.AccentHover = style.Hex("#ffd54f")
	t.AccentPressed = style.Hex("#ffb300")
	t.AccentText = style.Hex("#1c1608")
	t.InactiveAccent = style.Hex("#b26a00")
	t.Danger = style.Hex("#ef5350")
	t.Warning = style.Hex("#ffb74d")
	t.Success = style.Hex("#66bb6a")
	t.Selection = style.RGBA(255, 202, 40, 0.3)
	t.Focus = style.RGBA(255, 202, 40, 0.5)
	t.Inverse = style.Hex("#fff8e1")
	t.InverseText = style.Hex("#1c1608")
	return t
}

// CNYThemeDark / CNYThemeLight keep existing New Year red.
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
	cnyLight = t
	return cnyLight
}

var (
	cnyDark  *ui.Theme
	cnyLight *ui.Theme
	starDark  *ui.Theme
	starLight *ui.Theme
	roseDark  *ui.Theme
	roseLight *ui.Theme
	jadeDark  *ui.Theme
	jadeLight *ui.Theme
	indigoDark  *ui.Theme
	indigoLight *ui.Theme
)

// --- 满天星紫 (default): lavender → indigo ---
// #e8e8fc #b8bcf4 #9098e8 #6870d0 #4848b0 #282880
func starLightTheme() *ui.Theme {
	if starLight != nil {
		return starLight
	}
	t := ui.LightTheme()
	t.Background = style.Hex("#f5f3ff")
	t.Surface = style.Hex("#ebe7fe")
	t.SurfaceHover = style.Hex("#ddd6fc")
	t.SurfacePressed = style.Hex("#c4b5fd")
	t.Border = style.Hex("#d4ccfa")
	t.BorderStrong = style.Hex("#a5b4fc")
	t.Text = style.Hex("#1e1b4b")
	t.TextMuted = style.Hex("#5b6ee1")
	t.Accent = style.Hex("#5b6ee1")
	t.AccentHover = style.Hex("#7383ea")
	t.AccentPressed = style.Hex("#4a5ad0")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#a5b4fc")
	t.Danger = style.Hex("#dc2626")
	t.Warning = style.Hex("#d97706")
	t.Success = style.Hex("#16a34a")
	t.Selection = style.RGBA(91, 110, 225, 0.22)
	t.Focus = style.RGBA(91, 110, 225, 0.45)
	t.Inverse = style.Hex("#1e1b4b")
	t.InverseText = style.Hex("#ebe7fe")
	starLight = t
	return starLight
}

func starDarkTheme() *ui.Theme {
	if starDark != nil {
		return starDark
	}
	t := ui.DarkTheme()
	t.Background = style.Hex("#12101f")
	t.Surface = style.Hex("#1c1830")
	t.SurfaceHover = style.Hex("#282240")
	t.SurfacePressed = style.Hex("#342c50")
	t.Border = style.Hex("#3a3460")
	t.BorderStrong = style.Hex("#6870d0")
	t.Text = style.Hex("#eceafc")
	t.TextMuted = style.Hex("#a8a0d8")
	t.Accent = style.Hex("#8b9cf5")
	t.AccentHover = style.Hex("#a5b4fc")
	t.AccentPressed = style.Hex("#6d7ff0")
	t.AccentText = style.Hex("#12101f")
	t.InactiveAccent = style.Hex("#5b6ee1")
	t.Danger = style.Hex("#f87171")
	t.Warning = style.Hex("#fbbf24")
	t.Success = style.Hex("#4ade80")
	t.Selection = style.RGBA(139, 156, 245, 0.3)
	t.Focus = style.RGBA(139, 156, 245, 0.5)
	t.Inverse = style.Hex("#eceafc")
	t.InverseText = style.Hex("#12101f")
	starDark = t
	return starDark
}

// --- 粉红 rose ---
// #f9c6e8 #f4a0d8 #ef70c0 #e940a8 #d81890 #c00070
func roseLightTheme() *ui.Theme {
	if roseLight != nil {
		return roseLight
	}
	t := ui.LightTheme()
	t.Background = style.Hex("#fff5fa")
	t.Surface = style.Hex("#fdeef5")
	t.SurfaceHover = style.Hex("#fbcfe5")
	t.SurfacePressed = style.Hex("#f9a8d4")
	t.Border = style.Hex("#f9c6e8")
	t.BorderStrong = style.Hex("#f472b6")
	t.Text = style.Hex("#4a0a2e")
	t.TextMuted = style.Hex("#be185d")
	t.Accent = style.Hex("#ec4899")
	t.AccentHover = style.Hex("#f472b6")
	t.AccentPressed = style.Hex("#db2777")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#f9a8d4")
	t.Danger = style.Hex("#dc2626")
	t.Warning = style.Hex("#d97706")
	t.Success = style.Hex("#16a34a")
	t.Selection = style.RGBA(236, 72, 153, 0.22)
	t.Focus = style.RGBA(236, 72, 153, 0.45)
	t.Inverse = style.Hex("#4a0a2e")
	t.InverseText = style.Hex("#fdeef5")
	roseLight = t
	return roseLight
}

func roseDarkTheme() *ui.Theme {
	if roseDark != nil {
		return roseDark
	}
	t := ui.DarkTheme()
	t.Background = style.Hex("#1f0f18")
	t.Surface = style.Hex("#2e1824")
	t.SurfaceHover = style.Hex("#3d2030")
	t.SurfacePressed = style.Hex("#4c283c")
	t.Border = style.Hex("#5a3048")
	t.BorderStrong = style.Hex("#db2777")
	t.Text = style.Hex("#fce7f3")
	t.TextMuted = style.Hex("#f9a8d4")
	t.Accent = style.Hex("#f472b6")
	t.AccentHover = style.Hex("#f9a8d4")
	t.AccentPressed = style.Hex("#ec4899")
	t.AccentText = style.Hex("#1f0f18")
	t.InactiveAccent = style.Hex("#be185d")
	t.Danger = style.Hex("#f87171")
	t.Warning = style.Hex("#fbbf24")
	t.Success = style.Hex("#4ade80")
	t.Selection = style.RGBA(244, 114, 182, 0.3)
	t.Focus = style.RGBA(244, 114, 182, 0.5)
	t.Inverse = style.Hex("#fce7f3")
	t.InverseText = style.Hex("#1f0f18")
	roseDark = t
	return roseDark
}

// --- 翠绿 jade ---
// #b8f5b0 #80ef78 #48e048 #20c828 #10a820 #088818
func jadeLightTheme() *ui.Theme {
	if jadeLight != nil {
		return jadeLight
	}
	t := ui.LightTheme()
	t.Background = style.Hex("#f2fdf3")
	t.Surface = style.Hex("#e5fbe7")
	t.SurfaceHover = style.Hex("#c8f7cc")
	t.SurfacePressed = style.Hex("#a5f0ab")
	t.Border = style.Hex("#b8f5b0")
	t.BorderStrong = style.Hex("#4ade80")
	t.Text = style.Hex("#0a2e12")
	t.TextMuted = style.Hex("#15803d")
	t.Accent = style.Hex("#22c55e")
	t.AccentHover = style.Hex("#4ade80")
	t.AccentPressed = style.Hex("#16a34a")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#a5f0ab")
	t.Danger = style.Hex("#dc2626")
	t.Warning = style.Hex("#d97706")
	t.Success = style.Hex("#16a34a")
	t.Selection = style.RGBA(34, 197, 94, 0.22)
	t.Focus = style.RGBA(34, 197, 94, 0.45)
	t.Inverse = style.Hex("#0a2e12")
	t.InverseText = style.Hex("#e5fbe7")
	jadeLight = t
	return jadeLight
}

func jadeDarkTheme() *ui.Theme {
	if jadeDark != nil {
		return jadeDark
	}
	t := ui.DarkTheme()
	t.Background = style.Hex("#0c1a10")
	t.Surface = style.Hex("#14281a")
	t.SurfaceHover = style.Hex("#1c3624")
	t.SurfacePressed = style.Hex("#244430")
	t.Border = style.Hex("#2a5038")
	t.BorderStrong = style.Hex("#16a34a")
	t.Text = style.Hex("#e5fbe7")
	t.TextMuted = style.Hex("#a5f0ab")
	t.Accent = style.Hex("#4ade80")
	t.AccentHover = style.Hex("#86efac")
	t.AccentPressed = style.Hex("#22c55e")
	t.AccentText = style.Hex("#0c1a10")
	t.InactiveAccent = style.Hex("#15803d")
	t.Danger = style.Hex("#f87171")
	t.Warning = style.Hex("#fbbf24")
	t.Success = style.Hex("#4ade80")
	t.Selection = style.RGBA(74, 222, 128, 0.3)
	t.Focus = style.RGBA(74, 222, 128, 0.5)
	t.Inverse = style.Hex("#e5fbe7")
	t.InverseText = style.Hex("#0c1a10")
	jadeDark = t
	return jadeDark
}

// --- 靛蓝 indigo (blue → navy) ---
// #e0eaff #b0c4f0 #8098e0 #6078c0 #4058a0 #203878
func indigoLightTheme() *ui.Theme {
	if indigoLight != nil {
		return indigoLight
	}
	t := ui.LightTheme()
	t.Background = style.Hex("#f4f7ff")
	t.Surface = style.Hex("#e8eeff")
	t.SurfaceHover = style.Hex("#d4deff")
	t.SurfacePressed = style.Hex("#b0c4f0")
	t.Border = style.Hex("#c8d4f8")
	t.BorderStrong = style.Hex("#8098e0")
	t.Text = style.Hex("#0f1e4a")
	t.TextMuted = style.Hex("#3d5aa8")
	t.Accent = style.Hex("#4c6ef5")
	t.AccentHover = style.Hex("#6d8cff")
	t.AccentPressed = style.Hex("#3b5bdb")
	t.AccentText = style.Hex("#ffffff")
	t.InactiveAccent = style.Hex("#b0c4f0")
	t.Danger = style.Hex("#dc2626")
	t.Warning = style.Hex("#d97706")
	t.Success = style.Hex("#16a34a")
	t.Selection = style.RGBA(76, 110, 245, 0.22)
	t.Focus = style.RGBA(76, 110, 245, 0.45)
	t.Inverse = style.Hex("#0f1e4a")
	t.InverseText = style.Hex("#e8eeff")
	indigoLight = t
	return indigoLight
}

func indigoDarkTheme() *ui.Theme {
	if indigoDark != nil {
		return indigoDark
	}
	t := ui.DarkTheme()
	t.Background = style.Hex("#0c1428")
	t.Surface = style.Hex("#141e3a")
	t.SurfaceHover = style.Hex("#1c2a4c")
	t.SurfacePressed = style.Hex("#243660")
	t.Border = style.Hex("#2a3f70")
	t.BorderStrong = style.Hex("#3b5bdb")
	t.Text = style.Hex("#e8eeff")
	t.TextMuted = style.Hex("#b0c4f0")
	t.Accent = style.Hex("#748ffc")
	t.AccentHover = style.Hex("#91a7ff")
	t.AccentPressed = style.Hex("#4c6ef5")
	t.AccentText = style.Hex("#0c1428")
	t.InactiveAccent = style.Hex("#3d5aa8")
	t.Danger = style.Hex("#f87171")
	t.Warning = style.Hex("#fbbf24")
	t.Success = style.Hex("#4ade80")
	t.Selection = style.RGBA(116, 143, 252, 0.3)
	t.Focus = style.RGBA(116, 143, 252, 0.5)
	t.Inverse = style.Hex("#e8eeff")
	t.InverseText = style.Hex("#0c1428")
	indigoDark = t
	return indigoDark
}

// ApplyThemeLocked applies the theme pair for id on the current window context.
// Must run on the UI thread (view render or window.Update).
func ApplyThemeLocked(id string) {
	c := ui.Current()
	switch NormalizeTheme(id) {
	case ThemeStar:
		c.SetThemes(starLightTheme(), starDarkTheme())
	case ThemeCNY:
		c.SetThemes(CNYThemeLight(), CNYThemeDark())
	case ThemeSpring:
		c.SetThemes(springLight(), springDark())
	case ThemePorcelain:
		c.SetThemes(porcelainLight(), porcelainDark())
	case ThemeLotus:
		c.SetThemes(lotusLight(), lotusDark())
	case ThemeGold:
		c.SetThemes(goldLight(), goldDark())
	case ThemeRose:
		c.SetThemes(roseLightTheme(), roseDarkTheme())
	case ThemeJade:
		c.SetThemes(jadeLightTheme(), jadeDarkTheme())
	case ThemeIndigo:
		c.SetThemes(indigoLightTheme(), indigoDarkTheme())
	default:
		// system follow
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
	a.SetStatus(ThemeLabelFor(id))
}
