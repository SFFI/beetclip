package main

import (
	"testing"

	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo"
)

func TestToastLocales(t *testing.T) {
	zh := locales.In("zh-Hans")
	for _, tc := range []struct{ got, want string }{
		{zh.ToastCopied(), "复制"},
		{zh.ToastPasting(), "粘贴"},
		{zh.ToastUndo(), "撤回"},
		{zh.ToastSaved(), "保存"},
	} {
		if tc.got != tc.want {
			t.Errorf("zh-Hans toast = %q, want %q", tc.got, tc.want)
		}
	}
	en := locales.In("en")
	for _, tc := range []struct{ got, want string }{
		{en.ToastCopied(), "Copied"},
		{en.ToastPasting(), "Pasting..."},
		{en.ToastUndo(), "Undone"},
		{en.ToastSaved(), "Saved"},
	} {
		if tc.got != tc.want {
			t.Errorf("en toast = %q, want %q", tc.got, tc.want)
		}
	}
	for _, tc := range []struct{ got, want string }{
		{zh.QuickPickTitle(), "最近复制"},
		{zh.QuickPickHint(), "点击条目，自动填入当前输入框"},
		{zh.QuickPickEmpty(), "暂无历史"},
	} {
		if tc.got != tc.want {
			t.Errorf("zh-Hans quick picker = %q, want %q", tc.got, tc.want)
		}
	}
	for _, tc := range []struct{ got, want string }{
		{en.QuickPickTitle(), "Recent copies"},
		{en.QuickPickEmpty(), "No history yet"},
	} {
		if tc.got != tc.want {
			t.Errorf("en quick picker = %q, want %q", tc.got, tc.want)
		}
	}
}

func TestToastWidth(t *testing.T) {
	if got := toastWidth("复制"); got != 40 {
		t.Fatalf("toastWidth short = %d, want 40", got)
	}
	if got := toastWidth("Saved"); got != 67 {
		t.Fatalf("toastWidth Saved = %d, want 67", got)
	}
	if got := toastWidth("Pasting..."); got != 112 {
		t.Fatalf("toastWidth Pasting = %d, want 112", got)
	}
}

func TestAppVersionLabel(t *testing.T) {
	orig := mygo.App.Version()
	defer mygo.App.SetVersion(orig)
	for _, tc := range []struct{ version, want string }{
		{"1.3.0", "v1.3.0"},
		{"v1.3.0", "v1.3.0"},
		{"", ""},
	} {
		mygo.App.SetVersion(tc.version)
		if got := appVersionLabel(); got != tc.want {
			t.Errorf("appVersionLabel with version %q = %q, want %q", tc.version, got, tc.want)
		}
	}
}

func TestToastPosition(t *testing.T) {
	area := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}
	cases := []struct {
		name   string
		cursor mygo.Point
		area   mygo.Rectangle
		wantX  int
		wantY  int
	}{
		{"below-right of pointer", mygo.Point{X: 900, Y: 500}, area, 916, 520},
		{"flips left at right edge", mygo.Point{X: 1900, Y: 500}, area, 1848, 520},
		{"flips above at bottom edge", mygo.Point{X: 900, Y: 1070}, area, 916, 1038},
		{"flips both at bottom-right", mygo.Point{X: 1900, Y: 1070}, area, 1848, 1038},
		{"clamps inside tiny work area", mygo.Point{X: 40, Y: 12}, mygo.Rectangle{X: 0, Y: 0, Width: 80, Height: 25}, 8, 8},
		{"falls back without display info", mygo.Point{X: 100, Y: 200}, mygo.Rectangle{}, 116, 220},
		{"respects work area offset", mygo.Point{X: 2000, Y: 100}, mygo.Rectangle{X: 1920, Y: 0, Width: 1920, Height: 1080}, 2016, 120},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			x, y := toastPosition(tc.cursor, tc.area, keyToastWidth, keyToastHeight)
			if x != tc.wantX || y != tc.wantY {
				t.Fatalf("toastPosition(%+v, %+v) = (%d,%d), want (%d,%d)", tc.cursor, tc.area, x, y, tc.wantX, tc.wantY)
			}
		})
	}
}
