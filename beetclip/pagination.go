package main

import (
	"context"
	"sync/atomic"

	"github.com/beetclip/beetclip/internal/store"
)

const pageSize = 20

var (
	listLoading atomic.Bool
	favLoading  atomic.Bool
	listOffset  atomic.Int64
	favOffset   atomic.Int64
)

func (a *app) loadListWindow(delta int) {
	if !listLoading.CompareAndSwap(false, true) {
		return
	}
	defer listLoading.Store(false)
	off := int(listOffset.Load()) + delta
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
	off := int(favOffset.Load()) + delta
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
