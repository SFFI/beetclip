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

// themeSwatches renders color dots for all themes. Tooltip shows the name.
func (p *Panel) themeSwatches() {
	ui.Column().Style(s.Gap(6), s.Align(s.End)).Children(func() {
		ui.Dynamic(func() {
			cur := p.app.ThemeName.Get()
			// Two rows of three dots so the header stays compact.
			ids := appcore.AllThemeIDs()
			for row := 0; row < 2; row++ {
				row := row
				ui.Column().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
					for i := row * 3; i < (row+1)*3 && i < len(ids); i++ {
						id := ids[i]
						active := cur == id
						tip := locales.Theme() + ": " + appcore.ThemeLabelFor(id)
						btn := ui.Button("").
							Tooltip(tip).
							Style(
								s.Width(14), s.Height(14),
								s.Radius(7),
								s.Padding(0),
								s.Background(s.Hex(appcore.SwatchColor(id))),
								s.BorderWidth(2),
							)
						if active {
							btn = btn.Style(s.BorderColor(s.Palette.Accent))
						} else {
							btn = btn.Style(s.BorderColor(s.Palette.Border), s.Opacity(0.75))
						}
						btn.OnClick(func() { p.app.SetThemeID(id) })
					}
				})
			}
		})
	})
}
