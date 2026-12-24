package favorites

import (
	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/beetclip/beetclip/internal/ui/card"
	"github.com/beetclip/beetclip/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panel renders favorites and the favorite editor dialog.
type Panel struct {
	app *appcore.App
}

// NewPanel creates the favorites panel.
func NewPanel(a *appcore.App) *Panel { return &Panel{app: a} }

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
		Edit:   p.app.OpenFavorite,
	}
}

func (p *Panel) View() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
		// Own search box: history Query must not filter favorites.
		ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
			ui.TextInput(p.app.FavQuery).Placeholder(locales.SearchFavorites()).Style(s.Width(s.Fill)).OnChange(func() {
				p.app.RefreshFavorites()
			})
			ui.Text(locales.FavoritesHint()).Style(muted)
		})
		ui.ScrollView().TrackScroll(p.app.FavScroll).OnScroll(func(ev ui.ScrollEvent) bool {
			st := p.app.FavScroll
			if st == nil {
				return false
			}
			_, dy := ev.Distance()
			if dy > 0 && st.Y() >= st.MaxY()-480 {
				p.app.LoadMoreFavorites()
			} else if dy < 0 && st.Y() <= 80 {
				p.app.LoadPrevFavorites()
			}
			return false
		}).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Dynamic(func() {
				list := p.app.Favorites.Get()
				if len(list) == 0 {
					p.app.FavRows = nil
					ui.Text(locales.EmptyFavorites()).Style(muted)
					return
				}
				rows := make([]ui.Element, 0, len(list))
				for _, it := range list {
					rows = append(rows, card.Row(it, true, p.actions()))
				}
				p.app.FavRows = rows
			})
		})
	})
}

func (p *Panel) RenderDialog() {
	ui.Dialog(p.app.FavOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(360), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text(locales.FavoriteTitle()).Style(s.FontWeight(s.Bold))
			ui.Text(locales.NoteRequiredLabel()).Style(muted)
			ui.TextInput(p.app.FavNote).Placeholder(locales.NotePlaceholder())
			ui.Text(locales.TagsLabel()).Style(muted)
			ui.TextInput(p.app.FavTags).Placeholder(locales.TagsPlaceholder())
			ui.Text(p.app.FavError).Style(s.TextColor(s.Palette.Danger))
			ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.Cancel()).OnClick(func() { p.app.FavOpen.Set(false) })
				ui.PrimaryButton(locales.SaveFavorite()).OnClick(func() { p.app.SaveFavorite() })
			})
		})
	})
}
