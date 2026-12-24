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
	// Re-apply when ThemeName changes (and once on first render).
	ui.Effect(func() {
		appcore.ApplyThemeLocked(p.app.ThemeName.Get())
	})

	// Fixed chrome on top; tab body is a single shrinking region so
	// ScrollViews are clipped to the window and can scroll to the last row.
	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			// Header quote from locales/data/poems.json (rotates on a timer).
			ui.Text(p.app.Motto).
				Tooltip("BeetClip").
				Style(titleSt, s.MaxWidth(s.Fill), s.SingleLine(true), s.Grow(1))
			// Theme quick-switch: color swatches only; text lives in tooltips.
			p.themeSwatches()
		})

		ui.Segmented(p.app.Tab, locales.TabHistory(), locales.TabFavorites(), locales.TabPlugs(), locales.TabSettings())

		// Remaining height only — must shrink, not expand to content.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.MinHeight(0),
			s.Shrink(1),
			s.Grow(1),
			s.Gap(0),
		).Children(func() {
			ui.Show(func() bool { return p.app.Tab.Get() == 0 }, p.history.View)
			ui.Show(func() bool { return p.app.Tab.Get() == 1 }, p.favorites.View)
			ui.Show(func() bool { return p.app.Tab.Get() == 2 }, p.plugs.View)
			ui.Show(func() bool { return p.app.Tab.Get() == 3 }, p.settings.View)
		})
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
