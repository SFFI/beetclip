package search

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/beetclip/beetclip/internal/store"
)

// Local serves substring search over the SQLite store (default path).
type Local struct {
	st *store.Store
}

func NewLocal(st *store.Store) *Local { return &Local{st: st} }

func (l *Local) Name() string { return "local" }

func (l *Local) Health(ctx context.Context) Health {
	start := time.Now()
	_, err := l.st.List(ctx, "", false, 1)
	return Health{OK: err == nil, LatencyMS: time.Since(start).Milliseconds(), Detail: errText(err)}
}

func (l *Local) Index(ctx context.Context, docs []Doc) error  { return nil } // store is source of truth
func (l *Local) Delete(ctx context.Context, ids []string) error { return nil }

func (l *Local) Search(ctx context.Context, query string, limit int) (Result, error) {
	items, err := l.st.List(ctx, query, false, limit)
	if err != nil {
		return Result{}, err
	}
	hits := make([]Hit, 0, len(items))
	for _, it := range items {
		hits = append(hits, Hit{ID: it.ID, Score: 1})
	}
	return Result{Hits: hits, Total: len(hits), Backend: "local"}, nil
}

func (l *Local) Close() error { return nil }

func (l *Local) CacheOnly() bool { return false }

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// Router picks an active backend and falls back to local on failure.
type Router struct {
	mu       sync.RWMutex
	local    *Local
	active   Backend // nil means local
	fallback *Local
	lastErr  string
}

func NewRouter(local *Local) *Router {
	return &Router{local: local, fallback: local}
}

// SetActive installs an external backend (nil clears to local).
func (r *Router) SetActive(b Backend) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active != nil && r.active != b {
		_ = r.active.Close()
	}
	r.active = b
	if b == nil {
		r.lastErr = ""
	}
}

// dropActive clears a dead external backend without closing twice.
func (r *Router) dropActive() {
	r.mu.Lock()
	b := r.active
	r.active = nil
	r.mu.Unlock()
	if b != nil {
		_ = b.Close()
	}
}

// ActiveName returns current backend name.
func (r *Router) ActiveName() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.active != nil {
		return r.active.Name()
	}
	return r.local.Name()
}

// ActiveBackend returns the external backend, or nil when using local FTS.
func (r *Router) ActiveBackend() Backend {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.active
}

// IsActive reports whether the named external backend is currently installed.
func (r *Router) IsActive(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.active != nil && r.active.Name() == name
}

// LastError returns last external failure, if any.
func (r *Router) LastError() string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.lastErr
}

func (r *Router) Health(ctx context.Context) Health {
	r.mu.RLock()
	b := r.active
	r.mu.RUnlock()
	if b == nil {
		return r.local.Health(ctx)
	}
	return b.Health(ctx)
}

func (r *Router) Index(ctx context.Context, docs []Doc) error {
	r.mu.RLock()
	b := r.active
	r.mu.RUnlock()
	if b == nil {
		return nil
	}
	if err := b.Index(ctx, docs); err != nil {
		r.setErr(err)
		return err
	}
	r.clearErr()
	return nil
}

func (r *Router) Delete(ctx context.Context, ids []string) error {
	r.mu.RLock()
	b := r.active
	r.mu.RUnlock()
	if b == nil {
		return nil
	}
	if err := b.Delete(ctx, ids); err != nil {
		r.setErr(err)
		return err
	}
	r.clearErr()
	return nil
}

func (r *Router) Search(ctx context.Context, query string, limit int) (Result, error) {
	r.mu.RLock()
	b := r.active
	r.mu.RUnlock()
	if b == nil {
		return r.local.Search(ctx, query, limit)
	}
	// Cache-only backends never answer full-text; always local FTS.
	if b.CacheOnly() {
		res, err := r.local.Search(ctx, query, limit)
		if err == nil {
			res.Backend = "local+" + b.Name() + "-cache"
		}
		return res, err
	}
	res, err := b.Search(ctx, query, limit)
	if err != nil {
		r.setErr(err)
		// degrade to local and drop dead sidecar so UI reflects reality
		r.dropActive()
		lres, lerr := r.local.Search(ctx, query, limit)
		if lerr == nil {
			lres.Degraded = true
			lres.Backend = "local-fallback"
			return lres, nil
		}
		return Result{}, err
	}
	r.clearErr()
	res.Backend = b.Name()
	return res, nil
}

func (r *Router) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.active != nil {
		err := r.active.Close()
		r.active = nil
		return err
	}
	return nil
}

func (r *Router) setErr(err error) {
	r.mu.Lock()
	r.lastErr = err.Error()
	r.mu.Unlock()
}

func (r *Router) clearErr() {
	r.mu.Lock()
	r.lastErr = ""
	r.mu.Unlock()
}

// FilterIDs keeps only ids present in hit set (helper for UI).
func FilterIDs(hits []Hit) map[string]bool {
	m := make(map[string]bool, len(hits))
	for _, h := range hits {
		m[h.ID] = true
	}
	return m
}

// NormalizeQuery trims spaces.
func NormalizeQuery(q string) string { return strings.TrimSpace(q) }
