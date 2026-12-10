package search

import (
	"context"
)

// Doc is the document projected into external search backends.
type Doc struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Text       string   `json:"text"`
	Note       string   `json:"note"`
	Tags       []string `json:"tags"`
	CreatedAt  int64    `json:"created_at"`
	IsFavorite bool     `json:"is_favorite"`
}

// Hit is one search result.
type Hit struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
	// Snippet is optional backend-provided highlight.
	Snippet string `json:"snippet,omitempty"`
}

// Result of a Search call.
type Result struct {
	Hits  []Hit `json:"hits"`
	Total int   `json:"total"`
	// Backend names the implementation that served the query.
	Backend string `json:"backend"`
	// Degraded is true when local fallback served the query.
	Degraded bool `json:"degraded,omitempty"`
}

// Health reports sidecar/backend status.
type Health struct {
	OK        bool   `json:"ok"`
	Version   string `json:"version,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
	Detail    string `json:"detail,omitempty"`
}

// Backend is implemented by local FTS and by sidecar RPC clients.
type Backend interface {
	Name() string
	Health(ctx context.Context) Health
	Index(ctx context.Context, docs []Doc) error
	Delete(ctx context.Context, ids []string) error
	Search(ctx context.Context, query string, limit int) (Result, error)
	Close() error
	// CacheOnly reports whether this backend is a cache (not full-text).
	// Router always serves Search from local FTS for cache-only backends.
	CacheOnly() bool
}
