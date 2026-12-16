package main

import (
	"context"
	"math"
	"sync/atomic"
	"time"

	"github.com/beetclip/beetclip/internal/store"
	"github.com/egoist/mygo/ui"
)

const pageSize = 20

var (
	windowLockAt atomic.Int64 // ms timestamp of last window change
	listLoading  atomic.Bool
	favLoading   atomic.Bool
	listOffset   atomic.Int64
	favOffset    atomic.Int64
)

// windowReady reports whether another window change is allowed (cooldown).
// Prevents the ScrollTo after a page swap from immediately triggering
// another page load in the same wheel burst.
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
		return // already the newest page — nothing newer to go back to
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
	placeWindow(a.listScroll, delta)
}

// placeWindow puts the scrollbar at the edge the reader continues from:
// scrolling down loads an older page and shows it from its top, scrolling
// up loads a newer page and shows it from its bottom.
func placeWindow(st *ui.ScrollState, delta int) {
	if st == nil {
		return
	}
	if delta < 0 {
		st.ScrollTo(0, math.MaxFloat32)
		return
	}
	st.ScrollTo(0, 0)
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
	placeWindow(a.favScroll, delta)
}

func (a *app) loadMoreItems()     { a.loadListWindow(pageSize) }
func (a *app) loadPrevItems()     { a.loadListWindow(-pageSize) }
func (a *app) loadMoreFavorites() { a.loadFavWindow(pageSize) }
func (a *app) loadPrevFavorites() { a.loadFavWindow(-pageSize) }

func (a *app) resetListWindow() {
	listOffset.Store(0)
	favOffset.Store(0)
}

var _ = store.Item{}
