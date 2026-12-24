package locales

import "testing"

func TestRandomPoem(t *testing.T) {
	zh := RandomPoem("zh-Hans")
	if zh == "" || zh == "BeetClip" {
		// Chinese list should be non-empty after embed
		if len(LoadPoems().Chinese) == 0 {
			t.Fatal("chinese poems empty")
		}
	}
	en := RandomPoem("en")
	if en == "" {
		t.Fatal("empty english poem")
	}
	// Different locales should come from different lists when both non-empty.
	p := LoadPoems()
	if len(p.Chinese) > 0 && len(p.English) > 0 {
		inZH := false
		for _, s := range p.Chinese {
			if s == zh {
				inZH = true
			}
		}
		if !inZH {
			t.Fatalf("zh poem %q not in chinese list", zh)
		}
	}
}
