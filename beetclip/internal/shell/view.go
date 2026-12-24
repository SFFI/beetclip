package shell

import (
	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/internal/favorites"
	"github.com/beetclip/beetclip/internal/history"
	"github.com/beetclip/beetclip/internal/plugs"
	"github.com/beetclip/beetclip/internal/settings"
	"github.com/beetclip/beetclip/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panel is the main window shell: header, tabs, and panel routing.
type Panel struct {
	app       *appcore.App
	history   *history.Panel
	favorites *favorites.Panel
	settings  *settings.Panel
	plugs     *plugs.Panel
}

// NewPanel wires the shell to its panels.
func NewPanel(a *appcore.App, h *history.Panel, f *favorites.Panel, st *settings.Panel, pl *plugs.Panel) *Panel {
	return &Panel{app: a, history: h, favorites: f, settings: st, plugs: pl}
}

func (p *Panel) View() {
	// Theme is applied from main after Show (window.Update) and SetThemeID.
	// Do not call ui.Current()/SetThemes here: rebuilding during View or
	// Show dispose has crashed the app.

	// Fixed chrome on top; tab body is a single shrinking region so
	// ScrollViews are clipped to the window and can scroll to the last row.
	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			// Header quote from locales/data/poems.json (rotates on a timer).
			ui.Text(p.app.Motto).
				Tooltip("BeetClip").
				Style(titleSt, s.MaxWidth(s.Fill), s.SingleLine(true))
			// Theme quick-switch: color swatches only; text lives in tooltips.
			p.themeSwatches()
		})

		ui.Segmented(p.app.Tab, locales.TabHistory(), locales.TabFavorites(), locales.TabPlugs(), locales.TabSettings())
		// TabPanels: panels must not use ui.Row (dispose crash on mygo beta.15).
		ui.TabPanels(p.app.Tab,
			p.history.View,
			p.favorites.View,
			p.plugs.View,
			p.settings.View,
		)
	})

	p.favorites.RenderDialog()

	p.settings.RenderDialogs()

}

// themeSwatches renders two color dots for default / New Year themes.
// No permanent label — Tooltip shows the name on hover.
func (p *Panel) themeSwatches() {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Dynamic(func() {
			cur := p.app.ThemeName.Get()
			swatch := func(id string, col s.Color) {
				active := cur == id
				label := locales.ThemeDefault()
				if id == appcore.ThemeCNY {
					label = locales.ThemeCNY()
				}
				tip := locales.Theme() + ": " + label
				btn := ui.Button("").
					Tooltip(tip).
					Style(
						s.Width(16), s.Height(16),
						s.Radius(8),
						s.Padding(0),
						s.Background(col),
						s.BorderWidth(2),
					)
				if active {
					btn = btn.Style(s.BorderColor(s.Palette.Accent))
				} else {
					btn = btn.Style(s.BorderColor(s.Palette.Border), s.Opacity(0.7))
				}
				btn.OnClick(func() { p.app.SetThemeID(id) })
			}
			// Default = neutral (system follow); CNY = ramp mid red.
			swatch(appcore.ThemeDefault, s.Hex("#9ca3af"))
			swatch(appcore.ThemeCNY, s.Hex("#d94848"))
		})
	})
}
