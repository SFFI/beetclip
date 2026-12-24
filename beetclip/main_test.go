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

func testApp(t *testing.T) *appcore.App {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	rt := search.NewRouter(search.NewLocal(st))
	w := capture.NewWatcher(capture.Options{Store: st, Router: rt})
	return appcore.New(st, rt, w, t.TempDir(), t.TempDir())
}

// The view runs without a window in tests.
func TestViewRenders(t *testing.T) {
	a := testApp(t)
	a.Refresh()
	h := history.NewPanel(a)
	f := favorites.NewPanel(a)
	st := settings.NewPanel(a)
	pl := plugs.NewPanel(a)
	shellPanel := shell.NewPanel(a, h, f, st, pl)
	tt := ui.NewTester(shellPanel.View, 560, 720)
	if !tt.HasText("历史") {
		t.Errorf("missing tabs, texts %q", tt.Texts())
	}
	// Header shows a quote or BeetClip fallback — not required to be brand.
	if len(tt.Texts()) == 0 {
		t.Errorf("no texts rendered")
	}
}

func TestFavoriteNoteValidation(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	it, _, err := a.St.UpsertFromCapture(ctx, store.KindText, "x", store.HashText("x"), "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	a.FavItemID.Set(it.ID)
	a.FavNote.Set("   ")
	a.SaveFavorite()
	if a.FavError.Get() == "" {
		t.Fatal("expected note required error")
	}
	a.FavNote.Set("ok note")
	a.SaveFavorite()
	if a.FavOpen.Get() {
		t.Fatal("dialog should close after save")
	}
	got, err := a.St.GetItem(ctx, it.ID)
	if err != nil || !got.IsFavorite || got.Note != "ok note" {
		t.Fatalf("favorite not saved: %+v err=%v", got, err)
	}
}
