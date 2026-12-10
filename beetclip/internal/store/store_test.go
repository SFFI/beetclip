package store

import (
	"context"
	"path/filepath"
	"testing"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestUpsertAndDedupe(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	hash := HashText("hello world")

	it1, created, err := s.UpsertFromCapture(ctx, KindText, "hello world", hash, "", "", int64(len("hello world")))
	if err != nil || !created {
		t.Fatalf("first insert: it=%v created=%v err=%v", it1, created, err)
	}
	it2, created2, err := s.UpsertFromCapture(ctx, KindText, "hello world", hash, "", "", 11)
	if err != nil || created2 {
		t.Fatalf("dedupe expected: created=%v err=%v", created2, err)
	}
	if it1.ID != it2.ID {
		t.Fatalf("ids differ: %s vs %s", it1.ID, it2.ID)
	}
}

func TestFavoriteNoteRequired(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	it, _, err := s.UpsertFromCapture(ctx, KindText, "x", HashText("x"), "", "", 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddFavorite(ctx, it.ID, "  ", nil); err != ErrNoteRequired {
		t.Fatalf("want ErrNoteRequired, got %v", err)
	}
	if err := s.AddFavorite(ctx, it.ID, "my note", []string{"a", "b"}); err != nil {
		t.Fatalf("add favorite: %v", err)
	}
	got, err := s.GetItem(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !got.IsFavorite || got.Note != "my note" || len(got.Tags) != 2 {
		t.Fatalf("favorite state wrong: %+v", got)
	}
}

func TestFavoriteKeptOnPrune(t *testing.T) {
	s := openTest(t)
	s.SetLimit(3)
	ctx := context.Background()

	// Make one favorite
	fav, _, err := s.UpsertFromCapture(ctx, KindText, "keep-me", HashText("keep-me"), "", "", 7)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddFavorite(ctx, fav.ID, "important", nil); err != nil {
		t.Fatal(err)
	}

	// Add many non-favorites
	for i := 0; i < 10; i++ {
		text := string(rune('a' + i)) + "-item"
		if _, _, err := s.UpsertFromCapture(ctx, KindText, text, HashText(text), "", "", 1); err != nil {
			t.Fatal(err)
		}
	}

	// Favorite must still exist
	if _, err := s.GetItem(ctx, fav.ID); err != nil {
		t.Fatalf("favorite pruned: %v", err)
	}

	// Non-favorites beyond limit pruned
	list, err := s.List(ctx, "", false, 100)
	if err != nil {
		t.Fatal(err)
	}
	// limit 3 means total items <= 3 (favorites don't count toward auto-delete but do occupy rows until prune only removes non-fav)
	// Our prune only deletes non-favorites when total > limit. After prune, total may still be > limit if favorites remain.
	// At least: favorite is present and we don't have unbounded growth of non-favs beyond a small window.
	nonFav := 0
	for _, it := range list {
		if !it.IsFavorite {
			nonFav++
		}
	}
	if nonFav > 3 {
		t.Fatalf("too many non-favorites after prune: %d", nonFav)
	}
}

func TestRemoveFavoriteKeepsHistory(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	it, _, err := s.UpsertFromCapture(ctx, KindText, "keep", HashText("keep"), "", "", 4)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddFavorite(ctx, it.ID, "n", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveFavorite(ctx, it.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetItem(ctx, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.IsFavorite {
		t.Fatal("still favorite")
	}
}

func TestSearchByQuery(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	if _, _, err := s.UpsertFromCapture(ctx, KindText, "alpha unique", HashText("alpha unique"), "", "", 1); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.UpsertFromCapture(ctx, KindText, "beta", HashText("beta"), "", "", 1); err != nil {
		t.Fatal(err)
	}
	list, err := s.List(ctx, "alpha", false, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ContentText != "alpha unique" {
		t.Fatalf("search result: %+v", list)
	}
}
