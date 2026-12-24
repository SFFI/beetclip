package appcore

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo/i18n"
)

// SettingPoemInterval is minutes between header quote rotations.
const SettingPoemInterval = "poem_interval_min"

// DefaultPoemIntervalMin is used when unset or invalid.
const DefaultPoemIntervalMin = 5

// StartMottoTicker rotates the header quote on an interval. Call only after
// the window has set App.Update so Motto.Set never runs off the UI thread.
func (a *App) StartMottoTicker() {
	if a == nil || a.Update == nil || a.mottoRunning.Swap(true) {
		return
	}
	a.rotateMotto()
	go func() {
		last := time.Now()
		for range time.Minute {
			iv := a.PoemIntervalMinutes()
			if time.Since(last) >= time.Duration(iv)*time.Minute {
				a.rotateMotto()
				last = time.Now()
			}
		}
	}()
}

func (a *App) rotateMotto() {
	msg := locales.RandomPoem(i18n.Locale())
	a.updateUI(func() {
		a.Motto.Set(msg)
	})
}

// PoemIntervalMinutes returns the configured interval (min 1).
// Peek: called from a background ticker, not a UI binding.
func (a *App) PoemIntervalMinutes() int {
	if a == nil || a.PoemIntervalMin == nil {
		return DefaultPoemIntervalMin
	}
	n := a.PoemIntervalMin.Peek()
	if n < 1 {
		return DefaultPoemIntervalMin
	}
	return n
}

// SetPoemIntervalMin updates and persists the quote refresh interval.
func (a *App) SetPoemIntervalMin(n int) {
	if a == nil {
		return
	}
	if n < 1 {
		n = DefaultPoemIntervalMin
	}
	if n > 24*60 {
		n = 24 * 60
	}
	a.updateUI(func() {
		a.PoemIntervalMin.Set(n)
	})
	if a.St != nil {
		_ = a.St.SetSetting(context.Background(), SettingPoemInterval, strconv.Itoa(n))
	}
}

func loadPoemInterval(st interface {
	GetSetting(ctx context.Context, key string) (string, error)
}) int {
	v, err := st.GetSetting(context.Background(), SettingPoemInterval)
	if err != nil {
		return DefaultPoemIntervalMin
	}
	n, err := strconv.Atoi(strings.TrimSpace(v))
	if err != nil || n < 1 {
		return DefaultPoemIntervalMin
	}
	return n
}
