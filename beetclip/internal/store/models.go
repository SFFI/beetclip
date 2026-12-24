package store

import (
	"time"
)

// Kind distinguishes a single history payload.
const (
	KindText  = "text"
	KindImage = "image"
)

// Item is one ordinary history row: a single text or a single image.
type Item struct {
	ID          string
	Kind        string
	ContentText string
	ContentHash string
	ImagePath   string
	ThumbPath   string
	ByteSize    int64
	CreatedAt   time.Time
	LastSeenAt  time.Time
	IsFavorite  bool
	Note        string
	Tags        []string
	FavoritedAt time.Time
}

// Preview returns a short UI preview string.
func (it Item) Preview(max int) string {
	s := it.ContentText
	if it.Kind == KindImage {
		if s == "" {
			s = "[image]"
		}
	}
	runes := []rune(s)
	if max > 0 && len(runes) > max {
		return string(runes[:max]) + "…"
	}
	return s
}

// Favorite is the收藏 record bound to an item. Note is required.
type Favorite struct {
	ItemID      string
	Note        string
	Tags        []string
	FavoritedAt time.Time
}
