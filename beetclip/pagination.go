package main

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/beetclip/beetclip/internal/store"
)

const pageSize = 20

var (
	windowLockAt atomic.Int64 // ms timestamp of last window change
	listLoading  atomic.Bool
	favLoading  atomic.Bool
	listOffset  atomic.Int64
	favOffset   atomic.Int64
)


// windowReady reports whether another window change is allowed (cooldown).
// Prevents ScrollTo(0) after a page swap from immediately triggering the
// opposite page load (bouncing back to the top forever).
func windowReady() bool {
	return time.Now().UnixMilli()-windowLockAt.Load() > 500
}

func windowLocked() { windowLockAt.Store(time.Now().UnixMilli()) }

func (a *app) loadListWindow(delta int) {
	if !listLoading.CompareAndSwap(false, true) {
		return
	}
	defer listLoading.Store(false)
	cur := int(listOffset.Load())
	if delta < 0 && cur == 0 {
		return // already first page — nothing older to go back to
	}
	if !windowReady() {
		return
	}
	off := cur + delta
	if off < 0 {
		off = 0
	}
	page, err := a.st.ListPage(context.Background(), a.query.Get(), false, pageSize, off)
	if err != nil {
		return
	}
	if len(page) == 0 && delta > 0 {
		return
	}
	listOffset.Store(int64(off))
	windowLocked()
	a.moreAvail.Set(len(page) >= pageSize)
	a.items.Set(page)
	if a.listScroll != nil {
		a.listScroll.ScrollTo(0, 0)
	}
}

func (a *app) loadFavWindow(delta int) {
	if !favLoading.CompareAndSwap(false, true) {
		return
	}
	defer favLoading.Store(false)
	cur := int(favOffset.Load())
	if delta < 0 && cur == 0 {
		return
	}
	if !windowReady() {
		return
	}
	off := cur + delta
	if off < 0 {
		off = 0
	}
	page, err := a.st.ListPage(context.Background(), a.query.Get(), true, pageSize, off)
	if err != nil {
		return
	}
	if len(page) == 0 && delta > 0 {
		return
	}
	favOffset.Store(int64(off))
	windowLocked()
	a.favorites.Set(page)
	if a.favScroll != nil {
		a.favScroll.ScrollTo(0, 0)
	}
}

func (a *app) loadMoreItems()      { a.loadListWindow(pageSize) }
func (a *app) loadPrevItems()     { a.loadListWindow(-pageSize) }
func (a *app) loadMoreFavorites() { a.loadFavWindow(pageSize) }
func (a *app) loadPrevFavorites() { a.loadFavWindow(-pageSize) }

func (a *app) resetListWindow() {
	listOffset.Store(0)
	favOffset.Store(0)
}

var _ = store.Item{}
