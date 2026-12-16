package main

import (
	"context"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// thumbCache keeps decoded thumbnails so list rebuilds do not re-decode.
type thumbCache struct {
	mu    sync.Mutex
	items map[string]*ui.Bitmap
	order []string
	max   int
}

var thumbs = &thumbCache{items: map[string]*ui.Bitmap{}, max: 64}

func (c *thumbCache) thumbnail(path string) *ui.Bitmap {
	c.mu.Lock()
	if bm, ok := c.items[path]; ok {
		c.mu.Unlock()
		return bm
	}
	c.mu.Unlock()
	data := mustRead(path)
	if len(data) == 0 {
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

var lastListSig atomic.Value

func (a *app) refreshIfChanged() {
	ctx := context.Background()
	list, err := a.st.List(ctx, "", false, 80)
	if err != nil {
		return
	}
	sig := fmt.Sprintf("%d", len(list))
	if len(list) > 0 {
		sig += ":" + list[0].ID + ":" + strconv.FormatInt(list[0].LastSeenAt.UnixNano(), 10)
	}
	if lastListSig.Load() == sig {
		return
	}
	lastListSig.Store(sig)
	a.refresh()
}
