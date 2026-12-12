package search

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/beetclip/beetclip/internal/store"
)

func TestLocalSearch(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, _, err := st.UpsertFromCapture(ctx, store.KindText, "findme now", store.HashText("findme now"), "", "", 1); err != nil {
		t.Fatal(err)
	}
	l := NewLocal(st)
	res, err := l.Search(ctx, "findme", 10)
	if err != nil || res.Total != 1 {
		t.Fatalf("local search: res=%+v err=%v", res, err)
	}
}

func TestRouterFallback(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, _, err := st.UpsertFromCapture(ctx, store.KindText, "abc", store.HashText("abc"), "", "", 1); err != nil {
		t.Fatal(err)
	}
	r := NewRouter(NewLocal(st))
	res, err := r.Search(ctx, "abc", 5)
	if err != nil || res.Backend != "local" {
		t.Fatalf("expected local, got %+v err=%v", res, err)
	}
}

type fakeBackend struct {
	name      string
	cacheOnly bool
	searchErr error
	closed    bool
}

func (f *fakeBackend) Name() string { return f.name }
func (f *fakeBackend) Health(ctx context.Context) Health {
	return Health{OK: f.searchErr == nil}
}
func (f *fakeBackend) Index(ctx context.Context, docs []Doc) error    { return nil }
func (f *fakeBackend) Delete(ctx context.Context, ids []string) error { return nil }
func (f *fakeBackend) Search(ctx context.Context, query string, limit int) (Result, error) {
	if f.searchErr != nil {
		return Result{}, f.searchErr
	}
	return Result{Hits: []Hit{{ID: "x"}}, Total: 1, Backend: f.name}, nil
}
func (f *fakeBackend) Close() error    { f.closed = true; return nil }
func (f *fakeBackend) CacheOnly() bool { return f.cacheOnly }

func TestRouterCacheOnlyUsesLocalFTS(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, _, err := st.UpsertFromCapture(ctx, store.KindText, "hello cache", store.HashText("hello cache"), "", "", 1); err != nil {
		t.Fatal(err)
	}
	r := NewRouter(NewLocal(st))
	fb := &fakeBackend{name: "redis", cacheOnly: true}
	r.SetActive(fb)
	res, err := r.Search(ctx, "cache", 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Backend == "redis" {
		t.Fatalf("cache-only must not serve full-text: %+v", res)
	}
	if res.Total != 1 {
		t.Fatalf("expected local hit, got %+v", res)
	}
}

func TestRouterDropsDeadSidecar(t *testing.T) {
	st, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ctx := context.Background()
	if _, _, err := st.UpsertFromCapture(ctx, store.KindText, "alive", store.HashText("alive"), "", "", 1); err != nil {
		t.Fatal(err)
	}
	r := NewRouter(NewLocal(st))
	fb := &fakeBackend{name: "meilisearch", searchErr: context.DeadlineExceeded}
	r.SetActive(fb)
	res, err := r.Search(ctx, "alive", 5)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Degraded || res.Backend != "local-fallback" {
		t.Fatalf("expected degraded fallback: %+v", res)
	}
	if r.ActiveName() != "local" {
		t.Fatalf("dead sidecar should be dropped, active=%s", r.ActiveName())
	}
	if !fb.closed {
		t.Fatal("dead sidecar should be closed")
	}
}
