package appcore

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/beetclip/beetclip/internal/store"
	"github.com/egoist/mygo/ui"
)

const (
	pageSize     = 20
	pagesPerView = 2
	windowSize   = pageSize * pagesPerView
)

var (
	windowLockAt atomic.Int64 // ms timestamp of last window change
	listLoading  atomic.Bool
	favLoading   atomic.Bool
	listOffset   atomic.Int64
	favOffset    atomic.Int64
)

// windowReady reports whether another window change is allowed (cooldown).
// Prevents rolling over again from the same wheel burst.
func windowReady() bool {
	return time.Now().UnixMilli()-windowLockAt.Load() > 500
}

func windowLocked() { windowLockAt.Store(time.Now().UnixMilli()) }

// rowMetrics remembers laid-out row heights so a page sliding in can be
// measured before the frame that lays it out.
type RowMetrics struct {
	width    float32
	heights  map[string]float32
	gap      float32
	gapKnown bool
}

func (m *RowMetrics) reset() {
	m.width = 0
	m.heights = nil
	m.gap = 0
	m.gapKnown = false
}

// record reads the current rows' laid-out heights and the gap between rows.
func (m *RowMetrics) record(items []store.Item, rows []ui.Element) {
	if len(items) == 0 || len(rows) != len(items) {
		return
	}
	r0 := rows[0].LayoutBounds()
	if r0.H <= 0 {
		return
	}
	if m.width == 0 || r0.W != m.width {
		m.width = r0.W
		m.heights = make(map[string]float32, len(items))
		m.gap, m.gapKnown = 0, false
	}
	if m.heights == nil {
		m.heights = make(map[string]float32, len(items))
	}
	for i, it := range items {
		if h := rows[i].LayoutBounds().H; h > 0 {
			m.heights[it.ID] = h
		}
	}
	if len(rows) >= 2 {
		r1 := rows[1].LayoutBounds()
		if r1.H > 0 {
			if g := r1.Y - (r0.Y + r0.H); g >= 0 && g < 64 {
				m.gap, m.gapKnown = g, true
			}
		}
	}
}

// blockHeight returns the vertical space a run of rows takes, including the
// gap to the row after it, when every row was measured at the current width.
func (m *RowMetrics) blockHeight(items []store.Item) (float32, bool) {
	if len(items) == 0 {
		return 0, true
	}
	if len(m.heights) == 0 || !m.gapKnown {
		return 0, false
	}
	var h float32
	for _, it := range items {
		v, ok := m.heights[it.ID]
		if !ok || v <= 0 {
			return 0, false
		}
		h += v
	}
	return h + float32(len(items))*m.gap, true
}

// rowsShift returns how far down the row at index k sits from the first row.
func rowsShift(rows []ui.Element, k int) (float32, bool) {
	if k <= 0 || len(rows) <= k {
		return 0, false
	}
	r0 := rows[0].LayoutBounds()
	rk := rows[k].LayoutBounds()
	if r0.H <= 0 || rk.H <= 0 {
		return 0, false
	}
	return rk.Y - r0.Y, true
}

// slideWindow keeps the list at two pages (windowSize rows): scrolling toward
// older items appends the next older page, dropping the first page once the
// window is full, and scrolling toward newer items drops the last page and
// prepends the newer page. Scroll offset is shifted by the dropped/prepended
// rows so the visible rows stay put.
func (a *App) slideWindow(delta int, favorites bool) {
	loading, offset := &listLoading, &listOffset
	items, scroll, rows, metrics := a.Items, a.ListScroll, &a.ListRows, &a.ListMetrics
	if favorites {
		loading, offset = &favLoading, &favOffset
		items, scroll, rows, metrics = a.Favorites, a.FavScroll, &a.FavRows, &a.FavMetrics
	}
	if !loading.CompareAndSwap(false, true) {
		return
	}
	defer loading.Store(false)

	curStart := int(offset.Load())
	if delta < 0 && curStart == 0 {
		return // already at the newest window
	}
	if !windowReady() {
		return
	}
	curItems := items.Peek()
	if len(curItems) == 0 {
		return
	}
	metrics.record(curItems, *rows)

	var oldY float32
	if scroll != nil {
		oldY = scroll.Y()
	}
	ctx := context.Background()
	q := a.Query.Get()
	if favorites {
		q = a.FavQuery.Get()
	}

	if delta > 0 {
		end := curStart + len(curItems)
		page, err := a.St.ListPage(ctx, q, favorites, pageSize, end)
		if err != nil || len(page) == 0 {
			return
		}
		drop := 0
		if len(curItems) >= windowSize {
			drop = pageSize
		}
		shift, ok := float32(0), true
		if drop > 0 {
			shift, ok = rowsShift(*rows, drop)
			if !ok {
				shift, ok = metrics.blockHeight(curItems[:drop])
			}
		}
		next := make([]store.Item, 0, len(curItems)-drop+len(page))
		next = append(next, curItems[drop:]...)
		next = append(next, page...)
		offset.Store(int64(curStart + drop))
		windowLocked()
		a.MoreAvail.Set(len(page) >= pageSize)
		items.Set(next)
		if drop > 0 && ok && scroll != nil {
			target := oldY - shift
			if target < 0 {
				target = 0
			}
			scroll.ScrollTo(0, target)
		}
		return
	}

	newStart := curStart - pageSize
	if newStart < 0 {
		newStart = 0
	}
	page, err := a.St.ListPage(ctx, q, favorites, pageSize, newStart)
	if err != nil || len(page) == 0 {
		return
	}
	keep := pageSize
	if len(curItems) < keep {
		keep = len(curItems)
	}
	next := make([]store.Item, 0, len(page)+keep)
	next = append(next, page...)
	next = append(next, curItems[:keep]...)
	offset.Store(int64(newStart))
	windowLocked()
	a.MoreAvail.Set(true)
	items.Set(next)

	if inserted, ok := metrics.blockHeight(page); ok && scroll != nil {
		scroll.ScrollTo(0, oldY+inserted)
		return
	}
	a.restoreAfterPrepend(scroll, rows, oldY, len(page))
}

// restoreAfterPrepend corrects the scroll position once prepended rows that
// were never measured have been laid out, keeping the old first row anchored.
func (a *App) restoreAfterPrepend(scroll *ui.ScrollState, rows *[]ui.Element, oldY float32, prepended int) {
	if scroll == nil || len(*rows) == 0 {
		return
	}
	oldAnchorY := (*rows)[0].LayoutBounds().Y
	frames := 0
	ui.OnFrame(func(ui.Frame) bool {
		frames++
		if frames < 2 {
			return true
		}
		r := *rows
		if prepended < len(r) && len(r) > 0 && r[prepended].LayoutBounds().H > 0 {
			scroll.ScrollTo(0, oldY+r[prepended].LayoutBounds().Y-oldAnchorY)
		}
		return false
	})
}

func (a *App) LoadMoreItems()     { a.slideWindow(pageSize, false) }
func (a *App) LoadPrevItems()     { a.slideWindow(-pageSize, false) }
func (a *App) LoadMoreFavorites() { a.slideWindow(pageSize, true) }
func (a *App) LoadPrevFavorites() { a.slideWindow(-pageSize, true) }

func (a *App) ResetListWindow() {
	listOffset.Store(0)
	a.ListRows = nil
	a.ListMetrics.reset()
}

func (a *App) ResetFavWindow() {
	favOffset.Store(0)
	a.FavRows = nil
	a.FavMetrics.reset()
}
