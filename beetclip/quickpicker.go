package main

import (
	"context"
	"strings"
	"sync/atomic"
	"time"

	"github.com/beetclip/beetclip/internal/store"
	"github.com/beetclip/beetclip/internal/winutil"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	quickPickerLimit  = 12
	quickPickerWidth  = 360
	quickPickerHeight = 440
)

// quickPicker is a Win+V-like popup of recent clipboard history. Clicking an
// item copies it and pastes it into the window that was focused before the
// popup opened.
type quickPicker struct {
	app    *app
	win    *mygo.Window
	items  *ui.Store[[]store.Item]
	target atomic.Uintptr
}

func newQuickPicker(a *app) *quickPicker {
	p := &quickPicker{
		app:   a,
		items: ui.NewStore([]store.Item{}),
	}
	p.win = mygo.NewWindow(mygo.WindowOptions{
		Title:           "BeetClip",
		Width:           quickPickerWidth,
		Height:          quickPickerHeight,
		Frameless:       true,
		Transparent:     true,
		AlwaysOnTop:     true,
		SkipTaskbar:     true,
		DisableResize:   true,
		DisableMinimize: true,
		DisableMaximize: true,
		Hidden:          true,
		Content:         ui.View(p.view),
	})
	p.win.OnBlur(func() { p.win.Hide() })
	return p
}

func (p *quickPicker) show() {
	if p == nil || p.win == nil {
		return
	}
	if p.win.IsVisible() {
		p.hide()
		return
	}
	p.target.Store(winutil.Foreground())
	items, err := p.app.st.ListPage(context.Background(), "", false, quickPickerLimit, 0)
	if err != nil {
		items = nil
	}
	p.items.Set(items)
	point := mygo.Screen.CursorScreenPoint()
	area := mygo.Screen.DisplayNearestPoint(point).WorkArea
	x, y := toastPosition(point, area, quickPickerWidth, quickPickerHeight)
	p.win.SetPosition(x, y)
	p.win.Show()
	p.win.Focus()
}

func (p *quickPicker) hide() {
	if p.win != nil {
		p.win.Hide()
	}
}

func (p *quickPicker) choose(i int) {
	items := p.items.Peek()
	if i < 0 || i >= len(items) {
		return
	}
	it := items[i]
	target := p.target.Load()
	p.hide()
	if !p.app.copyToClipboard(it) {
		return
	}
	if target == 0 || !winutil.IsPasteTarget(target) {
		return
	}
	go func(hwnd uintptr) {
		// Give the clipboard and the target window a moment to settle.
		time.Sleep(80 * time.Millisecond)
		if !winutil.IsPasteTarget(hwnd) {
			return
		}
		if winutil.Foreground() != hwnd {
			if !winutil.Activate(hwnd) {
				return
			}
			time.Sleep(80 * time.Millisecond)
		}
		if winutil.Foreground() != hwnd || !winutil.IsPasteTarget(hwnd) {
			return
		}
		winutil.PasteInto(hwnd)
	}(target)
}

// openMain opens the full window while keeping the original paste target.
func (p *quickPicker) openMain() {
	target := p.target.Load()
	p.hide()
	showMain()
	if target != 0 && p.app != nil {
		p.app.prevFocus = target
	}
}

func (p *quickPicker) view() {
	ui.Column().Style(
		s.Width(s.Fill), s.Height(s.Fill),
		s.Padding(10), s.Gap(8),
		s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(locales.QuickPickTitle()).Style(s.FontWeight(s.Bold))
			ui.Button(locales.Cancel()).Style(s.MinWidth(64)).OnClick(func() { p.hide() })
		})
		ui.Text(locales.QuickPickHint()).Style(muted)
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Dynamic(func() {
				list := p.items.Get()
				if len(list) == 0 {
					ui.Text(locales.QuickPickEmpty()).Style(muted)
					return
				}
				for i, it := range list {
					p.row(i, it)
				}
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.Button(locales.TrayOpen()).OnClick(func() { p.openMain() })
		})
	})
}

func (p *quickPicker) row(i int, it store.Item) ui.Element {
	if it.Kind == store.KindImage && it.ThumbPath != "" {
		return ui.ButtonBase().Style(
			s.Width(s.Fill), s.Padding(8), s.Radius(6),
			s.Hover(s.Background(s.Palette.Background)),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				if bm := thumbs.thumbnail(it.ThumbPath); bm != nil {
					ui.Image(bm).Style(s.Width(80), s.Height(80), s.Radius(4))
				} else {
					ui.Text(locales.ImagePlaceholder()).Style(muted)
				}
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Text(it.LastSeenAt.Format("2006-01-02 15:04")).Style(muted, s.FontSize(11))
					ui.Text(locales.ImagePlaceholder()).Style(muted)
				})
			})
		}).OnClick(func() { p.choose(i) })
	}
	text := strings.ReplaceAll(it.Preview(120), "\n", " ")
	return ui.ButtonBase().Style(
		s.Width(s.Fill), s.Padding(8), s.Radius(6),
		s.Hover(s.Background(s.Palette.Background)),
	).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			ui.Text(it.LastSeenAt.Format("2006-01-02 15:04")).Style(muted, s.FontSize(11))
			ui.Text(text).Style(s.Width(s.Fill))
		})
	}).OnClick(func() { p.choose(i) })
}
