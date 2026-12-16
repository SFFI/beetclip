package main

import (
	"context"
	"sync/atomic"

	"github.com/beetclip/beetclip/internal/store"
)

const pageSize = 20

var listLoading atomic.Bool
var favLoading atomic.Bool

func (a *app) loadMoreItems() {
	if !listLoading.CompareAndSwap(false, true) {
		return
	}
	defer listLoading.Store(false)
	if !a.moreAvail.Get() {
		return
	}
	cur := a.items.Peek()
	page, err := a.st.ListPage(context.Background(), a.query.Get(), false, pageSize, len(cur))
	if err != nil {
		return
	}
	if len(page) == 0 {
		a.moreAvail.Set(false)
		return
	}
	a.items.Set(append(append([]store.Item{}, cur...), page...))
	if len(page) < pageSize {
		a.moreAvail.Set(false)
	}
}

func (a *app) loadMoreFavorites() {
	if !favLoading.CompareAndSwap(false, true) {
		return
	}
	defer favLoading.Store(false)
	if !a.moreAvail.Get() {
		return
	}
	cur := a.favorites.Peek()
	page, err := a.st.ListPage(context.Background(), a.query.Get(), true, pageSize, len(cur))
	if err != nil {
		return
	}
	if len(page) == 0 {
		a.moreAvail.Set(false)
		return
	}
	a.favorites.Set(append(append([]store.Item{}, cur...), page...))
	if len(page) < pageSize {
		a.moreAvail.Set(false)
	}
}
