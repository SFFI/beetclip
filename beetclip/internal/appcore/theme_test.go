package appcore

import "testing"

func TestNormalizeTheme(t *testing.T) {
	cases := map[string]string{
		"":          ThemeStar,
		"star":      ThemeStar,
		"满天星紫":      ThemeStar,
		"default":   ThemeDefault,
		"system":    ThemeDefault,
		"CNY":       ThemeCNY,
		"newyear":   ThemeCNY,
		"spring":    ThemeSpring,
		"初春":        ThemeSpring,
		"porcelain": ThemePorcelain,
		"青花瓷":       ThemePorcelain,
		"lotus":     ThemeLotus,
		"藕荷":        ThemeLotus,
		"gold":      ThemeGold,
		"rose":      ThemeRose,
		"jade":      ThemeJade,
		"indigo":    ThemeIndigo,
		"unknown":   ThemeStar,
	}
	for in, want := range cases {
		if got := NormalizeTheme(in); got != want {
			t.Fatalf("NormalizeTheme(%q)=%q want %q", in, got, want)
		}
	}
}

func TestThemeRegistry(t *testing.T) {
	if len(AllThemeIDs()) != 10 {
		t.Fatalf("want 10 themes, got %d", len(AllThemeIDs()))
	}
	if AllThemeIDs()[0] != ThemeStar {
		t.Fatalf("star should be default first, got %q", AllThemeIDs()[0])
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
	if SwatchColor(ThemeStar) == SwatchColor(ThemeRose) {
		t.Fatal("star and rose should differ")
	}
}
