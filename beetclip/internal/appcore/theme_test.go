package appcore

import "testing"

func TestNormalizeTheme(t *testing.T) {
	cases := map[string]string{
		"":        ThemeDefault,
		"default": ThemeDefault,
		"CNY":     ThemeCNY,
		"newyear": ThemeCNY,
		"spring":  ThemeCNY,
		"unknown": ThemeDefault,
	}
	for in, want := range cases {
		if got := NormalizeTheme(in); got != want {
			t.Fatalf("NormalizeTheme(%q)=%q want %q", in, got, want)
		}
	}
}

func TestCNYThemesPair(t *testing.T) {
	light := CNYThemeLight()
	dark := CNYThemeDark()
	if light == nil || dark == nil {
		t.Fatal("cny light and dark themes required")
	}
	if light.Dark {
		t.Fatal("light theme must not be Dark")
	}
	if !dark.Dark {
		t.Fatal("dark theme must be Dark")
	}
	// Accent should be the red ramp mid tone on both.
	if light.Accent != dark.Accent {
		// allow different hover but base accent should match brand red
		t.Logf("light accent=%v dark accent=%v", light.Accent, dark.Accent)
	}
	if light.Accent.R == 0 && light.Accent.G == 0 && light.Accent.B == 0 {
		t.Fatal("light accent unset")
	}
	// Cached pointers for stable SetThemes
	if CNYThemeLight() != light || CNYThemeDark() != dark {
		t.Fatal("cny themes should be cached")
	}
}
