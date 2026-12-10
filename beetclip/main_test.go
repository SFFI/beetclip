package main

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/beetclip/beetclip/internal/capture"
	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/egoist/mygo/ui"
)

func testApp(t *testing.T) *app {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	rt := search.NewRouter(search.NewLocal(st))
	w := capture.NewWatcher(capture.Options{Store: st, Router: rt})
	return newApp(st, rt, w, t.TempDir(), t.TempDir())
}

// The view runs without a window in tests.
func TestViewRenders(t *testing.T) {
	a := testApp(t)
	a.refresh()
	tt := ui.NewTester(a.view, 560, 720)
	if !tt.HasText("BeetClip") {
		t.Errorf("missing title, texts %q", tt.Texts())
	}
	if !tt.HasText("历史") {
		t.Errorf("missing tabs, texts %q", tt.Texts())
	}
}

func TestFavoriteNoteValidation(t *testing.T) {
	a := testApp(t)
	ctx := context.Background()
	it, _, err := a.st.UpsertFromCapture(ctx, store.KindText, "x", store.HashText("x"), "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	a.favItemID.Set(it.ID)
	a.favNote.Set("   ")
	a.saveFavorite()
	if a.favError.Get() == "" {
		t.Fatal("expected note required error")
	}
	a.favNote.Set("ok note")
	a.saveFavorite()
	if a.favOpen.Get() {
		t.Fatal("dialog should close after save")
	}
	got, err := a.st.GetItem(ctx, it.ID)
	if err != nil || !got.IsFavorite || got.Note != "ok note" {
		t.Fatalf("favorite not saved: %+v err=%v", got, err)
	}
}
