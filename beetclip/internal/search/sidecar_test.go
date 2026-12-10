package search

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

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

func TestSidecarMockEndToEnd(t *testing.T) {
	// Build mock binary into temp
	out := filepath.Join(t.TempDir(), "mockbin")
	if runtimeWindows() {
		out += ".exe"
	}
	cmd := exec.Command("go", "build", "-o", out, ".")
	cmd.Dir = filepath.Join("..", "..", "plugins", "search", "mock")
	// fix path relative to this test file
	cmd.Dir = filepath.Join(findRepoRoot(t), "plugins", "search", "mock")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build mock: %v\n%s", err, b)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	sc, err := StartSidecar(ctx, "mock", out, nil)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer sc.Close()

	h := sc.Health(ctx)
	if !h.OK {
		t.Fatalf("health: %+v", h)
	}
	docs := []Doc{{ID: "1", Kind: "text", Text: "hello beet", CreatedAt: 1}}
	if err := sc.Index(ctx, docs); err != nil {
		t.Fatal(err)
	}
	res, err := sc.Search(ctx, "beet", 10)
	if err != nil || res.Total != 1 {
		t.Fatalf("search: %+v err=%v", res, err)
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
	// no external → local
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
func (f *fakeBackend) Index(ctx context.Context, docs []Doc) error  { return nil }
func (f *fakeBackend) Delete(ctx context.Context, ids []string) error { return nil }
func (f *fakeBackend) Search(ctx context.Context, query string, limit int) (Result, error) {
	if f.searchErr != nil {
		return Result{}, f.searchErr
	}
	return Result{Hits: []Hit{{ID: "x"}}, Total: 1, Backend: f.name}, nil
}
func (f *fakeBackend) Close() error     { f.closed = true; return nil }
func (f *fakeBackend) CacheOnly() bool  { return f.cacheOnly }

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
	fb := &fakeBackend{name: "memcached", cacheOnly: true}
	r.SetActive(fb)
	res, err := r.Search(ctx, "cache", 10)
	if err != nil {
		t.Fatal(err)
	}
	if res.Backend == "memcached" {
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

func runtimeWindows() bool {
	return os.PathSeparator == '\\'
}

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			break
		}
		dir = parent
	}
	t.Fatal("go.mod not found")
	return ""
}
