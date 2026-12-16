package main

import (
	"fmt"
	"time"

	"github.com/beetclip/beetclip/internal/winutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// memBall is a small always-on-top window showing process memory (MB).
type memBall struct {
	win   *mygo.Window
	shown *ui.Signal[bool]
	mb    *ui.Signal[float64]
}

func newMemBall() *memBall {
	return &memBall{
		shown: ui.NewSignal(false),
		mb:    ui.NewSignal(float64(0)),
	}
}

func (m *memBall) view() {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(48),
	).Material(glass.Glass{}).Children(func() {
		ui.Text(func() string {
			return formatMB(m.mb.Get())
		}).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
		ui.Text("内存").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}

func formatMB(mb float64) string {
	if mb >= 1024 {
		return strconvF(mb/1024, 1) + "G"
	}
	return strconvF(mb, 0) + "M"
}

func strconvF(v float64, prec int) string {
	return fmt.Sprintf("%.*f", prec, v)
}

func (m *memBall) show() {
	if m.win == nil {
		m.win = mygo.NewWindow(mygo.WindowOptions{
			Frameless:       true,
			Transparent:     true,
			AlwaysOnTop:     true,
			SkipTaskbar:     true,
			DisableResize:   true,
			DisableMinimize: true,
			DisableMaximize: true,
			Width:           88,
			Height:          88,
			Content:         ui.View(m.view),
		})
		m.win.OnClose(func(e *mygo.CloseEvent) {
			// Hide instead of destroy so the toggle stays cheap.
			e.PreventDefault()
			m.win.Hide()
			m.shown.Set(false)
		})
		go func() {
			t := time.NewTicker(2 * time.Second)
			defer t.Stop()
			for range t.C {
				if m.win == nil {
					return
				}
				mb := winutil.ProcessMB()
				m.win.Update(func() { m.mb.Set(mb) })
			}
		}()
	}
	// Park near the primary display's top-right corner on first show.
	if d := mygo.Screen.PrimaryDisplay(); d.WorkArea.Width > 0 {
		m.win.SetPosition(d.WorkArea.X+d.WorkArea.Width-112, d.WorkArea.Y+16)
	}
	m.win.Show()
	m.shown.Set(true)
}

func (m *memBall) hide() {
	if m.win != nil {
		m.win.Hide()
	}
	m.shown.Set(false)
}

func (m *memBall) toggle() {
	if m.shown.Get() {
		m.hide()
	} else {
		m.show()
	}
}
