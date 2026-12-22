package card

import s "github.com/egoist/mygo/style"

var (
	muted  = s.TextColor(s.Palette.TextMuted)
	cardSt = s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(6), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface))
)
