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

func TestSettingsTabRender(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	rt := search.NewRouter(search.NewLocal(st))
	w := capture.NewWatcher(capture.Options{Store: st, Router: rt})
	a := appcore.New(st, rt, w, t.TempDir(), t.TempDir())
	a.Tab.Set(3)
	h := history.NewPanel(a)
	f := favorites.NewPanel(a)
	sp := settings.NewPanel(a)
	pl := plugs.NewPanel(a)
	shellPanel := shell.NewPanel(a, h, f, sp, pl)
	for i := 0; i <= 3; i++ {
		a.Tab.Set(i)
		tt := ui.NewTester(shellPanel.View, 560, 720)
		t.Logf("tab %d texts=%d sample=%q", i, len(tt.Texts()), tt.Texts())
	}
}
