package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/internal/capture"
	"github.com/beetclip/beetclip/internal/favorites"
	"github.com/beetclip/beetclip/internal/history"
	"github.com/beetclip/beetclip/internal/plugs"
	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/internal/settings"
	"github.com/beetclip/beetclip/internal/shell"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/egoist/mygo/ui"
)

func TestRapidTabSwitch(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	rt := search.NewRouter(search.NewLocal(st))
	w := capture.NewWatcher(capture.Options{Store: st, Router: rt})
	a := appcore.New(st, rt, w, t.TempDir(), t.TempDir())
	h := history.NewPanel(a)
	f := favorites.NewPanel(a)
	sp := settings.NewPanel(a)
	pl := plugs.NewPanel(a)
	shellPanel := shell.NewPanel(a, h, f, sp, pl)
	// Create once, then flip tabs many times on same tester if possible
	tt := ui.NewTester(shellPanel.View, 560, 720)
	for i := 0; i < 40; i++ {
		a.Tab.Set(i % 4)
		// NewTester remakes view each time in some versions; also try refresh
		_ = tt
	}
	// remake view many times
	for i := 0; i < 20; i++ {
		a.Tab.Set(i % 4)
		tt = ui.NewTester(shellPanel.View, 560, 720)
	}
}
