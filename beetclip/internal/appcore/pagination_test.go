package appcore

import (
	"testing"

	"github.com/beetclip/beetclip/internal/store"
)

func TestPageWindowSize(t *testing.T) {
	if pageSize != 20 || pagesPerView != 2 || windowSize != 40 {
		t.Fatalf("pageSize=%d pagesPerView=%d windowSize=%d, want 20/2/40", pageSize, pagesPerView, windowSize)
	}
}

func TestRowMetricsBlockHeight(t *testing.T) {
	items := []store.Item{{ID: "a"}, {ID: "b"}, {ID: "c"}}
	m := RowMetrics{
		heights:  map[string]float32{"a": 10, "b": 20, "c": 30},
		gap:      5,
		gapKnown: true,
	}
	if got, ok := m.blockHeight(items); !ok || got != 75 {
		t.Fatalf("blockHeight = %v,%v, want 75,true", got, ok)
	}
	if got, ok := m.blockHeight([]store.Item{{ID: "missing"}}); ok {
		t.Fatalf("blockHeight with unknown item = %v,true, want false", got)
	}
	m.gapKnown = false
	if _, ok := m.blockHeight(items); ok {
		t.Fatal("blockHeight without measured gap should be false")
	}
	m.reset()
	if m.heights != nil || m.gapKnown {
		t.Fatal("reset did not clear metrics")
	}
}
