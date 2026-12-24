package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
)

const defaultHistoryLimit = 500

var (
	ErrNoteRequired = errors.New("favorite note is required")
	ErrNotFound     = errors.New("not found")
)

// Store persists clipboard history and favorites in SQLite.
type Store struct {
	db    *sqlite.DB
	mu    sync.Mutex
	limit int
}

// Open creates schema at path (absolute; parent must exist).
func Open(ctx context.Context, path string) (*Store, error) {
	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}
	db, err := sqlite.Open(ctx, path, sqlite.OpenOptions{})
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, limit: defaultHistoryLimit}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) SetLimit(n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n > 0 {
		s.limit = n
	}
}

func (s *Store) migrate(ctx context.Context) error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS items (
			id TEXT PRIMARY KEY,
			kind TEXT NOT NULL,
			content_text TEXT NOT NULL DEFAULT '',
			content_hash TEXT NOT NULL,
			image_path TEXT NOT NULL DEFAULT '',
			thumb_path TEXT NOT NULL DEFAULT '',
			byte_size INTEGER NOT NULL DEFAULT 0,
			created_at INTEGER NOT NULL,
			last_seen_at INTEGER NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_items_hash ON items(content_hash)`,
		`CREATE INDEX IF NOT EXISTS idx_items_last_seen ON items(last_seen_at DESC)`,
		`CREATE TABLE IF NOT EXISTS favorites (
			item_id TEXT PRIMARY KEY,
			note TEXT NOT NULL,
			tags TEXT NOT NULL DEFAULT '[]',
			favorited_at INTEGER NOT NULL,
			FOREIGN KEY(item_id) REFERENCES items(id) ON DELETE CASCADE
		)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Execute(ctx, q); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return nil
}

// HashText content-hash for dedupe.
func HashText(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// UpsertFromCapture inserts or refreshes one ordinary history entry
// (a single text or a single image). Returns the item and whether a new row was created.
func (s *Store) UpsertFromCapture(ctx context.Context, kind, text, hash, imagePath, thumbPath string, byteSize int64) (Item, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now().UnixMilli()
	existingID, err := s.lookupHash(ctx, hash)
	if err != nil {
		return Item{}, false, err
	}

	if existingID != "" {
		if _, err := s.db.Execute(ctx,
			`UPDATE items SET last_seen_at = ?, content_text = ?, image_path = ?, thumb_path = ?, byte_size = ? WHERE id = ?`,
			now, text, imagePath, thumbPath, byteSize, existingID); err != nil {
			return Item{}, false, err
		}
		it, err := s.GetItem(ctx, existingID)
		return it, false, err
	}

	id := newID()
	if _, err := s.db.Execute(ctx,
		`INSERT INTO items (id, kind, content_text, content_hash, image_path, thumb_path, byte_size, created_at, last_seen_at)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		id, kind, text, hash, imagePath, thumbPath, byteSize, now, now); err != nil {
		return Item{}, false, err
	}
	if err := s.pruneLocked(ctx); err != nil {
		return Item{}, false, err
	}
	it, err := s.GetItem(ctx, id)
	return it, true, err
}

func (s *Store) lookupHash(ctx context.Context, hash string) (string, error) {
	rows, err := s.db.Query(ctx, `SELECT id FROM items WHERE content_hash = ? ORDER BY last_seen_at DESC LIMIT 1`, hash)
	if err != nil {
		return "", err
	}
	for _, row := range rows.Values {
		if len(row) > 0 {
			if id, ok := row[0].(string); ok {
				return id, nil
			}
		}
	}
	return "", nil
}

// pruneLocked deletes oldest non-favorite items beyond limit. Caller holds s.mu.
func (s *Store) pruneLocked(ctx context.Context) error {
	limit := s.limit

	rows, err := s.db.Query(ctx, `SELECT COUNT(*) FROM items`)
	if err != nil {
		return err
	}
	var total int64
	for _, row := range rows.Values {
		if len(row) > 0 {
			total = toInt64(row[0])
		}
	}
	if total <= int64(limit) {
		return nil
	}
	excess := total - int64(limit)
	_, err = s.db.Execute(ctx, `
		DELETE FROM items WHERE id IN (
			SELECT i.id FROM items i
			LEFT JOIN favorites f ON f.item_id = i.id
			WHERE f.item_id IS NULL
			ORDER BY i.last_seen_at ASC
			LIMIT ?
		)`, excess)
	return err
}

// GetItem by id, joined with favorite if any.
func (s *Store) GetItem(ctx context.Context, id string) (Item, error) {
	rows, err := s.db.Query(ctx, `
		SELECT i.id, i.kind, i.content_text, i.content_hash, i.image_path, i.thumb_path, i.byte_size,
		       i.created_at, i.last_seen_at,
		       COALESCE(f.note, ''), COALESCE(f.tags, '[]'), COALESCE(f.favorited_at, 0)
		FROM items i
		LEFT JOIN favorites f ON f.item_id = i.id
		WHERE i.id = ?`, id)
	if err != nil {
		return Item{}, err
	}
	for _, row := range rows.Values {
		return scanItem(row)
	}
	return Item{}, ErrNotFound
}

// List returns history newest-first. If favoritesOnly, only收藏 items.
// query filters by substring on text or note when non-empty.
func (s *Store) List(ctx context.Context, query string, favoritesOnly bool, limit int) ([]Item, error) {
	return s.ListPage(ctx, query, favoritesOnly, limit, 0)
}

// ListPage returns a page of items (offset for pagination).
func (s *Store) ListPage(ctx context.Context, query string, favoritesOnly bool, limit, offset int) ([]Item, error) {
	if limit <= 0 {
		limit = 200
	}
	q := strings.TrimSpace(query)
	sql := `
		SELECT i.id, i.kind, i.content_text, i.content_hash, i.image_path, i.thumb_path, i.byte_size,
		       i.created_at, i.last_seen_at,
		       COALESCE(f.note, ''), COALESCE(f.tags, '[]'), COALESCE(f.favorited_at, 0)
		FROM items i
		LEFT JOIN favorites f ON f.item_id = i.id
		WHERE 1=1`
	args := []any{}
	if favoritesOnly {
		sql += ` AND f.item_id IS NOT NULL`
	}
	if q != "" {
		sql += ` AND (i.content_text LIKE ? OR f.note LIKE ?)`
		like := "%" + q + "%"
		args = append(args, like, like)
	}
	sql += ` ORDER BY i.last_seen_at DESC LIMIT ? OFFSET ?`
	if offset < 0 {
		offset = 0
	}
	args = append(args, limit, offset)

	rows, err := s.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Item, 0, len(rows.Values))
	for _, row := range rows.Values {
		it, err := scanItem(row)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}

// AddFavorite attaches a required note (and optional tags) to an item.
func (s *Store) AddFavorite(ctx context.Context, itemID, note string, tags []string) error {
	note = strings.TrimSpace(note)
	if note == "" {
		return ErrNoteRequired
	}
	if tags == nil {
		tags = []string{}
	}
	tagJSON, err := json.Marshal(tags)
	if err != nil {
		return err
	}
	if _, err := s.GetItem(ctx, itemID); err != nil {
		return err
	}
	_, err = s.db.Execute(ctx, `
		INSERT INTO favorites (item_id, note, tags, favorited_at) VALUES (?,?,?,?)
		ON CONFLICT(item_id) DO UPDATE SET note=excluded.note, tags=excluded.tags`,
		itemID, note, string(tagJSON), time.Now().UnixMilli())
	return err
}

// UpdateFavorite changes note/tags of an existing favorite.
func (s *Store) UpdateFavorite(ctx context.Context, itemID, note string, tags []string) error {
	return s.AddFavorite(ctx, itemID, note, tags)
}

// RemoveFavorite deletes the favorite row; the history item remains.
func (s *Store) RemoveFavorite(ctx context.Context, itemID string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM favorites WHERE item_id = ?`, itemID)
	return err
}

// DeleteItem removes a history row (cascade drops favorite).
func (s *Store) DeleteItem(ctx context.Context, itemID string) error {
	_, err := s.db.Execute(ctx, `DELETE FROM items WHERE id = ?`, itemID)
	return err
}

// ClearNonFavorites deletes ordinary history only.
func (s *Store) ClearNonFavorites(ctx context.Context) (int64, error) {
	res, err := s.db.Execute(ctx, `
		DELETE FROM items WHERE id IN (
			SELECT i.id FROM items i
			LEFT JOIN favorites f ON f.item_id = i.id
			WHERE f.item_id IS NULL
		)`)
	if err != nil {
		return 0, err
	}
	return res.Changes, nil
}

// ListByIDs loads items preserving the given id order (for search hit lists).
func (s *Store) ListByIDs(ctx context.Context, ids []string) ([]Item, error) {
	out := make([]Item, 0, len(ids))
	for _, id := range ids {
		it, err := s.GetItem(ctx, id)
		if err != nil {
			continue
		}
		out = append(out, it)
	}
	return out, nil
}

// GetSetting returns setting value or "" if missing.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	rows, err := s.db.Query(ctx, `SELECT value FROM settings WHERE key = ?`, key)
	if err != nil {
		return "", err
	}
	for _, row := range rows.Values {
		if len(row) > 0 {
			return toString(row[0]), nil
		}
	}
	return "", nil
}

// SetSetting upserts a key-value setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.Execute(ctx, `
		INSERT INTO settings (key, value) VALUES (?,?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, value)
	return err
}

// ItemDocs projects rows for external search backends.
func (s *Store) ItemDocs(ctx context.Context, ids []string) ([]map[string]any, error) {
	out := make([]map[string]any, 0, len(ids))
	for _, id := range ids {
		it, err := s.GetItem(ctx, id)
		if err != nil {
			continue
		}
		out = append(out, map[string]any{
			"id":          it.ID,
			"kind":        it.Kind,
			"text":        it.ContentText,
			"note":        it.Note,
			"tags":        it.Tags,
			"created_at":  it.CreatedAt.UnixMilli(),
			"is_favorite": it.IsFavorite,
		})
	}
	return out, nil
}

// AllIDs returns every item id (for sidecar reindex).
func (s *Store) AllIDs(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT id FROM items ORDER BY last_seen_at DESC`)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(rows.Values))
	for _, row := range rows.Values {
		if len(row) > 0 {
			if id, ok := row[0].(string); ok {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

func scanItem(row []any) (Item, error) {
	if len(row) < 12 {
		return Item{}, fmt.Errorf("short row: %d", len(row))
	}
	it := Item{
		ID:          toString(row[0]),
		Kind:        toString(row[1]),
		ContentText: toString(row[2]),
		ContentHash: toString(row[3]),
		ImagePath:   toString(row[4]),
		ThumbPath:   toString(row[5]),
		ByteSize:    toInt64(row[6]),
		CreatedAt:   time.UnixMilli(toInt64(row[7])),
		LastSeenAt:  time.UnixMilli(toInt64(row[8])),
		Note:        toString(row[9]),
	}
	if err := json.Unmarshal([]byte(toString(row[10])), &it.Tags); err != nil {
		it.Tags = []string{}
	}
	favAt := toInt64(row[11])
	it.IsFavorite = favAt > 0
	if it.IsFavorite {
		it.FavoritedAt = time.UnixMilli(favAt)
	}
	return it, nil
}

func toString(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case []byte:
		return string(t)
	case nil:
		return ""
	default:
		return fmt.Sprint(t)
	}
}

func toInt64(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case int:
		return int64(t)
	case float64:
		return int64(t)
	case nil:
		return 0
	default:
		var n int64
		fmt.Sscan(toString(v), &n)
		return n
	}
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		n := time.Now().UnixNano()
		for i := range b {
			b[i] = byte(n >> (8 * (i % 8)))
		}
	}
	return hex.EncodeToString(b)
}
