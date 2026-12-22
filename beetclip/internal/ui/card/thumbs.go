package card

import (
	"os"
	"sync"

	"github.com/egoist/mygo/ui"
)

type thumbCache struct {
	mu    sync.Mutex
	items map[string]*ui.Bitmap
	order []string
	max   int
}

var thumbs = &thumbCache{items: map[string]*ui.Bitmap{}, max: 64}

// Thumbnail decodes and caches an item thumbnail.
func Thumbnail(path string) *ui.Bitmap { return thumbs.thumbnail(path) }

func (c *thumbCache) thumbnail(path string) *ui.Bitmap {
	c.mu.Lock()
	if bm, ok := c.items[path]; ok {
		c.mu.Unlock()
		return bm
	}
	c.mu.Unlock()
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return nil
	}
	bm, err := ui.DecodeBitmapScaled(data, 128)
	if err != nil || bm == nil {
		return nil
	}
	c.mu.Lock()
	if _, ok := c.items[path]; !ok {
		c.order = append(c.order, path)
		c.items[path] = bm
		for len(c.order) > c.max {
			old := c.order[0]
			c.order = c.order[1:]
			if old != path {
				if b, ok := c.items[old]; ok {
					b.ReleasePixels()
				}
				delete(c.items, old)
			}
		}
	}
	c.mu.Unlock()
	return bm
}
