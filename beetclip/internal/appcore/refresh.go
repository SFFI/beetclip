package appcore

import (
	"context"
	"fmt"
	"strconv"
	"sync/atomic"
)

var lastListSig atomic.Value

// RefreshIfChanged refreshes the list only when its signature changed.
func (a *App) RefreshIfChanged() {
	ctx := context.Background()
	list, err := a.St.List(ctx, "", false, 80)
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
	a.Refresh()
}
