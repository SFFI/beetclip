package main

import (
	"sync"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	keyToastFontSize = 12 // DIPs
	keyToastWidth    = 40
	keyToastHeight   = 20
	keyToastOffsetX  = 16
	keyToastOffsetY  = 20
	keyToastDuration = 1400 * time.Millisecond
)

// keyToast is a small click-through, never-focused overlay window that
// acknowledges a copy or paste right beside the pointer. One window is reused
// for every message.
type keyToast struct {
	win  *mygo.Window
	text *ui.Signal[string]

	mu    sync.Mutex
	gen   uint64
	timer *time.Timer
}

func newKeyToast() *keyToast {
	t := &keyToast{text: ui.NewSignal("")}
	t.win = mygo.NewWindow(mygo.WindowOptions{
		Title:             "BeetClip",
		Width:             keyToastWidth,
		Height:            keyToastHeight,
		Frameless:         true,
		Transparent:       true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableResize:     true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFocus:      true,
		DisableShadow:     true,
		IgnoreMouseEvents: true,
		Hidden:            true,
		Vibrancy:          mygo.VibrancyAcrylic,
		VibrancyTint:      "rgba(255, 255, 255, 0.08)",
		CornerRadius:      0,
		Content:           ui.View(t.view),
	})
	return t
}

func (t *keyToast) view() {
	ui.Column().Style(
		s.Width(keyToastWidth), s.Height(keyToastHeight),
		s.Align(s.Center), s.Justify(s.Center),
		s.Radius(10),
	).Material(glass.Glass{
		Style:   glass.Regular,
		Clarity: 0.25,
		Tint:    s.RGBA(255, 255, 255, 0.10),
	}).Children(func() {
		ui.Text(func() string { return t.text.Get() }).Style(
			s.FontSize(keyToastFontSize),
			s.FontWeight(s.Bold),
			s.TextColor(s.RGB(255, 255, 255)),
		)
	})
}

// notify shows msg beside the pointer and keeps it there for keyToastDuration.
func toastWidth(msg string) int {
	n := utf8.RuneCountInString(msg)
	if n <= 2 {
		return keyToastWidth
	}
	w := keyToastWidth + (n-2)*9
	if w > 120 {
		w = 120
	}
	return w
}

func (t *keyToast) notify(msg string) {
	if t == nil || t.win == nil {
		return
	}
	p := mygo.Screen.CursorScreenPoint()
	d := mygo.Screen.DisplayNearestPoint(p)
	w := toastWidth(msg)
	x, y := toastPosition(p, d.WorkArea, w, keyToastHeight)

	t.mu.Lock()
	defer t.mu.Unlock()
	if t.timer != nil {
		t.timer.Stop()
	}
	t.gen++
	gen := t.gen
	t.win.Update(func() { t.text.Set(msg) })
	t.win.SetSize(w, keyToastHeight)
	t.win.SetPosition(x, y)
	t.win.ShowInactive()
	t.timer = time.AfterFunc(keyToastDuration, func() { t.dismiss(gen) })
}

func (t *keyToast) dismiss(gen uint64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.gen != gen {
		return
	}
	t.win.Hide()
}

// toastPosition places a w×h toast beside the pointer, flipping above or to
// the left and clamping inside area when the pointer is near an edge.
func toastPosition(cursor mygo.Point, area mygo.Rectangle, w, h int) (int, int) {
	if area.Width <= 0 || area.Height <= 0 {
		return cursor.X + keyToastOffsetX, cursor.Y + keyToastOffsetY
	}
	const margin = 8
	const flipGap = 12

	x := cursor.X + keyToastOffsetX
	if x+w > area.X+area.Width-margin {
		x = cursor.X - w - flipGap
	}
	y := cursor.Y + keyToastOffsetY
	if y+h > area.Y+area.Height-margin {
		y = cursor.Y - h - flipGap
	}

	minX := area.X + margin
	maxX := area.X + area.Width - w - margin
	if maxX < minX {
		maxX = minX
	}
	if x > maxX {
		x = maxX
	}
	if x < minX {
		x = minX
	}
	minY := area.Y + margin
	maxY := area.Y + area.Height - h - margin
	if maxY < minY {
		maxY = minY
	}
	if y > maxY {
		y = maxY
	}
	if y < minY {
		y = minY
	}
	return x, y
}
