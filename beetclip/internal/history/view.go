package history

import (
	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/beetclip/beetclip/internal/ui/card"
	"github.com/beetclip/beetclip/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panel renders the clipboard history list.
type Panel struct {
	app   *appcore.App
	quick *QuickPicker
}

// NewPanel creates the history panel.
func NewPanel(a *appcore.App) *Panel {
	return &Panel{app: a, quick: New(a)}
}

// Quick returns the recent-copy popup owned by this panel.
func (p *Panel) Quick() *QuickPicker { return p.quick }

func (p *Panel) actions() card.Actions {
	return card.Actions{
		Copy:     p.app.CopyToClipboard,
		Activate: p.app.OnItemClick,
		ToggleFavorite: func(it store.Item) {
			if it.IsFavorite {
				p.app.Unfavorite(it.ID)
			} else {
				p.app.OpenFavorite(it)
			}
		},
		Delete: p.app.DeleteItem,
	}
}

// hrow lays children side-by-side without ui.Row: ui.Row inside TabPanels
// panics on dispose (nil unsubscribe) in mygo beta.15.
func hrow() ui.Element {
	return ui.Column().Style(
		s.Width(s.Fill),
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
	)
}

func (p *Panel) View() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
		hrow().Children(func() {
			ui.TextInput(p.app.Query).Placeholder(locales.SearchHistory()).Style(s.Width(s.Fill)).OnChange(func() { p.app.Refresh() })
			ui.Button(locales.Refresh()).OnClick(func() { p.app.Refresh() })
			ui.Button(locales.ClearNonFav()).OnClick(func() { p.app.ClearNonFav() })
		})

		ui.ScrollView().TrackScroll(p.app.ListScroll).OnScroll(func(ev ui.ScrollEvent) bool {
			st := p.app.ListScroll
			if st == nil {
				return false
			}
			_, dy := ev.Distance()
			if dy > 0 && st.Y() >= st.MaxY()-480 {
				p.app.LoadMoreItems()
			} else if dy < 0 && st.Y() <= 80 {
				p.app.LoadPrevItems()
			}
			return false
		}).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Dynamic(func() {
				list := p.app.Items.Get()
				if len(list) == 0 {
					p.app.ListRows = nil
					ui.Text(locales.EmptyHistory()).Style(muted)
					return
				}
				rows := make([]ui.Element, 0, len(list))
				for _, it := range list {
					rows = append(rows, card.Row(it, false, p.actions()))
				}
				p.app.ListRows = rows
			})
		})
	})
}
