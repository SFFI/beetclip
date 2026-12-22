package shell

import s "github.com/egoist/mygo/style"

var (
	pageStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10))
	muted     = s.TextColor(s.Palette.TextMuted)
	titleSt   = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
)
