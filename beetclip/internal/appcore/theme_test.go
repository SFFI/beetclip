package appcore

import "testing"

func TestNormalizeTheme(t *testing.T) {
	cases := map[string]string{
		"":          ThemeDefault,
		"default":   ThemeDefault,
		"CNY":       ThemeCNY,
		"newyear":   ThemeCNY,
		"spring":    ThemeSpring,
		"初春":        ThemeSpring,
		"porcelain": ThemePorcelain,
		"青花瓷":       ThemePorcelain,
		"lotus":     ThemeLotus,
		"藕荷":        ThemeLotus,
		"gold":      ThemeGold,
		"unknown":   ThemeDefault,
	}
	for in, want := range cases {
		if got := NormalizeTheme(in); got != want {
			t.Fatalf("NormalizeTheme(%q)=%q want %q", in, got, want)
		}
	}
}

func TestThemeRegistry(t *testing.T) {
	if len(AllThemeIDs()) != 6 {
		t.Fatalf("want 6 themes, got %d", len(AllThemeIDs()))
	}
	seen := map[string]bool{}
	for _, id := range AllThemeIDs() {
		if seen[NormalizeTheme(id)] {
			t.Fatalf("duplicate theme %q", id)
		}
		seen[NormalizeTheme(id)] = true
		if SwatchColor(id) == "" {
			t.Fatalf("empty swatch for %q", id)
		}
		if ThemeLabelFor(id) == "" {
			t.Fatalf("empty label for %q", id)
		}
	}
}

func TestSwatchColorsDiffer(t *testing.T) {
	if SwatchColor(ThemeCNY) == SwatchColor(ThemeSpring) {
		t.Fatal("cny and spring should differ")
	}
	if SwatchColor(ThemeDefault) == "" {
		t.Fatal("default color empty")
	}
}
