package card

import (
	"strings"

	"github.com/beetclip/beetclip/internal/store"
	"github.com/beetclip/beetclip/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Actions are the row operations provided by the owning panel.
type Actions struct {
	Copy           func(store.Item) bool
	Activate       func(store.Item)
	ToggleFavorite func(store.Item)
	Delete         func(id string)
	// Edit opens the favorite note/tags editor; nil hides the button.
	Edit func(store.Item)
}

// Row renders one history or favorite card.
func Row(it store.Item, showNote bool, actions Actions) ui.Element {
	// Same bottom gap for history and favorites so both lists breathe.
	st := s.Of(cardSt, s.MarginBottom(6))
	// Horizontal Column instead of ui.Row: ui.Row inside TabPanels panics
	// on dispose (mygo beta.15 nil unsubscribe).
	hrow := func(styles ...s.Attr) func(func()) {
		base := []s.Attr{s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center)}
		base = append(base, styles...)
		return func(children func()) {
			ui.Column().Style(base...).Children(children)
		}
	}
	return ui.Column().Style(st).Children(func() {
		hrow(s.Justify(s.SpaceBetween))(
			func() {
				ui.Text(it.LastSeenAt.Format("2006-01-02 15:04")).Style(muted)
				ui.Column().Style(s.Direction(s.Horizontal), s.Gap(2)).Children(func() {
					ui.ButtonBase().Style(s.Padding(4), s.Radius(6)).
						Children(func() {
							ui.Icon(iconCopy).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
						}).
						OnClick(func() { actions.Copy(it) })
					favSVG := iconStarOutline
					favColor := s.Palette.TextMuted
					if it.IsFavorite {
						favSVG = iconStar
						favColor = s.Palette.Success
					}
					ui.ButtonBase().Style(s.Padding(4), s.Radius(6)).
						Children(func() {
							ui.Icon(favSVG).Style(s.FontSize(15), s.TextColor(favColor))
						}).
						OnClick(func() { actions.ToggleFavorite(it) })
					if showNote && actions.Edit != nil {
						ui.ButtonBase().Style(s.Padding(4), s.Radius(6)).
							Tooltip(locales.EditNote()).
							Children(func() {
								ui.Icon(iconEdit).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
							}).
							OnClick(func() { actions.Edit(it) })
					}
					ui.ButtonBase().Style(s.Padding(4), s.Radius(6)).
						Children(func() {
							ui.Icon(iconTrash).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
						}).
						OnClick(func() { actions.Delete(it.ID) })
				})
			},
		)

		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(4, 0)).
			OnClick(func() { actions.Activate(it) }).
			Children(func() {
				if it.Kind == store.KindImage && it.ThumbPath != "" {
					if bm := Thumbnail(it.ThumbPath); bm != nil {
						ui.Image(bm).Style(s.Width(96), s.Height(96), s.Radius(4))
					} else {
						ui.Text(locales.ImagePlaceholder()).Style(muted)
					}
				} else if it.Kind == store.KindImage {
					ui.Text(locales.ImagePlaceholder()).Style(muted)
				} else {
					ui.Text(it.Preview(200)).Style(s.Width(s.Fill))
				}
				if showNote && it.Note != "" {
					ui.Text(locales.NotePrefix() + it.Note).Style(muted)
					if len(it.Tags) > 0 {
						ui.Text(locales.TagsPrefix() + strings.Join(it.Tags, ", ")).Style(muted)
					}
				}
			})
	})
}
