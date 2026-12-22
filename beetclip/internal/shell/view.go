package shell

import (
	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/internal/favorites"
	"github.com/beetclip/beetclip/internal/history"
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
}

// NewPanel wires the shell to its panels.
func NewPanel(a *appcore.App, h *history.Panel, f *favorites.Panel, st *settings.Panel) *Panel {
	return &Panel{app: a, history: h, favorites: f, settings: st}
}

func (p *Panel) View() {
	// Fixed chrome on top; tab body is a single shrinking region so
	// ScrollViews are clipped to the window and can scroll to the last row.
	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text("BeetClip").Style(titleSt)
			ui.Text(p.app.Status).Style(muted)
		})

		ui.Segmented(p.app.Tab, locales.TabHistory(), locales.TabFavorites(), locales.TabSettings())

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
			ui.Show(func() bool { return p.app.Tab.Get() == 2 }, p.settings.View)
		})
	})

	p.favorites.RenderDialog()

	p.settings.RenderDialogs()

}
