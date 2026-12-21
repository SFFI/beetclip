//go:build windows

package winutil

import "testing"

func TestIsQtWindowClass(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"Qt51514QWindowIcon", true},
		{"Qt6QWindowIcon", true},
		{"Edit", false},
		{"RichEdit", false},
		{"Chrome_WidgetWin_1", false},
		{"", false},
	} {
		if got := isQtWindowClass(tc.name); got != tc.want {
			t.Errorf("isQtWindowClass(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestIsChromiumPasteClass(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"Chrome_WidgetWin_1", true},
		{"Chrome_WidgetWin_0", true},
		{"Chrome_RenderWidgetHostHWND", true},
		{"Qt51514QWindowIcon", false},
		{"Edit", false},
		{"", false},
	} {
		if got := isChromiumPasteClass(tc.name); got != tc.want {
			t.Errorf("isChromiumPasteClass(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
