package locales

import (
	_ "embed"
	"encoding/json"
	"math/rand"
	"strings"
	"sync"
)

//go:embed data/poems.json
var poemsJSON []byte

// Poems are the inspirational lines shown in the window header.
type Poems struct {
	Chinese []string `json:"chinese"`
	English []string `json:"English"`
}

var (
	poemsOnce sync.Once
	poemsData Poems
)

// LoadPoems parses the embedded poems catalog once.
func LoadPoems() Poems {
	poemsOnce.Do(func() {
		if err := json.Unmarshal(poemsJSON, &poemsData); err != nil {
			// Keep empty lists; callers fall back to BeetClip.
			return
		}
	})
	return poemsData
}

// RandomPoem picks a line for locale ("zh*", Chinese; otherwise English).
// Falls back to "BeetClip" when the list is empty.
func RandomPoem(locale string) string {
	p := LoadPoems()
	list := p.English
	if strings.HasPrefix(strings.ToLower(locale), "zh") {
		list = p.Chinese
	}
	if len(list) == 0 {
		// Prefer Chinese if English missing, else brand fallback.
		if len(p.Chinese) > 0 && !strings.HasPrefix(strings.ToLower(locale), "zh") {
			// still empty english — use chinese only if locale zh already handled
		}
		if len(list) == 0 {
			list = p.Chinese
		}
	}
	if len(list) == 0 {
		return "BeetClip"
	}
	return list[rand.Intn(len(list))]
}
