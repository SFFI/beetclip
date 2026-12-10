package capture

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/egoist/mygo"
)

// Options for the clipboard watcher.
type Options struct {
	ImageDir       string
	MaxTextBytes   int64
	IgnoreSelf     bool
	Debounce       time.Duration
	OnNewItem      func(it store.Item, created bool)
	Router         *search.Router
	Store          *store.Store
}

// Watcher polls/listens to the system clipboard and writes history.
type Watcher struct {
	opts Options

	mu         sync.Mutex
	off        func()
	lastHash   string
	paused     atomic.Bool
	selfWrite  atomic.Bool
	stop       chan struct{}
	stopped    chan struct{}
}

func NewWatcher(opts Options) *Watcher {
	if opts.Debounce <= 0 {
		opts.Debounce = 150 * time.Millisecond
	}
	if opts.MaxTextBytes <= 0 {
		opts.MaxTextBytes = 1 << 20 // 1 MiB
	}
	return &Watcher{opts: opts, stop: make(chan struct{}), stopped: make(chan struct{})}
}

// Start registers clipboard change listener.
func (w *Watcher) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.off != nil {
		return
	}
	var timer *time.Timer
	var timerMu sync.Mutex
	w.off = mygo.Clipboard.OnChanged(func() {
		if w.paused.Load() {
			return
		}
		timerMu.Lock()
		if timer != nil {
			timer.Stop()
		}
		timer = time.AfterFunc(w.opts.Debounce, func() {
			w.captureOnce()
		})
		timerMu.Unlock()
	})
	go func() {
		defer close(w.stopped)
		<-w.stop
	}()
}

// Stop unregisters and waits.
func (w *Watcher) Stop() {
	w.mu.Lock()
	off := w.off
	w.off = nil
	w.mu.Unlock()
	if off != nil {
		off()
	}
	select {
	case <-w.stop:
	default:
		close(w.stop)
	}
	<-w.stopped
}

// Pause / Resume temporary capture control (tray menu).
func (w *Watcher) Pause()  { w.paused.Store(true) }
func (w *Watcher) Resume() { w.paused.Store(false) }
func (w *Watcher) Paused() bool { return w.paused.Load() }

// MarkSelfWrite suppresses the next capture (when we write the clipboard ourselves).
func (w *Watcher) MarkSelfWrite() {
	w.selfWrite.Store(true)
	// clear shortly after so a user copy still records
	time.AfterFunc(400*time.Millisecond, func() { w.selfWrite.Store(false) })
}

func (w *Watcher) captureOnce() {
	if w.paused.Load() {
		return
	}
	if w.opts.IgnoreSelf && w.selfWrite.Swap(false) {
		// one-shot consume: still allow if user copied quickly after? we consumed once
		// Actually Swap returns previous; if true we skip this event
		return
	}
	// Prefer image if available non-empty; else text.
	if img := mygo.Clipboard.ReadImage(); len(img) > 0 {
		w.recordImage(img)
		return
	}
	text := mygo.Clipboard.ReadText()
	if strings.TrimSpace(text) == "" {
		return
	}
	if int64(len(text)) > w.opts.MaxTextBytes {
		log.Printf("capture: skip oversized text %d bytes", len(text))
		return
	}
	w.recordText(text)
}

func (w *Watcher) recordText(text string) {
	hash := store.HashText(text)
	w.mu.Lock()
	if hash == w.lastHash {
		w.mu.Unlock()
		return
	}
	w.lastHash = hash
	w.mu.Unlock()

	ctx := context.Background()
	it, created, err := w.opts.Store.UpsertFromCapture(ctx, store.KindText, text, hash, "", "", int64(len(text)))
	if err != nil {
		log.Printf("capture text: %v", err)
		return
	}
	w.afterInsert(it, created)
}

func (w *Watcher) recordImage(img []byte) {
	hash := store.HashText(string(img))
	w.mu.Lock()
	if hash == w.lastHash {
		w.mu.Unlock()
		return
	}
	w.lastHash = hash
	w.mu.Unlock()

	if err := os.MkdirAll(w.opts.ImageDir, 0o755); err != nil {
		log.Printf("capture image dir: %v", err)
		return
	}
	name := hash[:16] + ".png"
	path := filepath.Join(w.opts.ImageDir, name)
	if err := os.WriteFile(path, img, 0o644); err != nil {
		log.Printf("capture image write: %v", err)
		return
	}
	ctx := context.Background()
	it, created, err := w.opts.Store.UpsertFromCapture(ctx, store.KindImage, "", hash, path, path, int64(len(img)))
	if err != nil {
		log.Printf("capture image: %v", err)
		return
	}
	w.afterInsert(it, created)
}

func (w *Watcher) afterInsert(it store.Item, created bool) {
	if w.opts.Router != nil {
		docs, err := w.opts.Store.ItemDocs(context.Background(), []string{it.ID})
		if err == nil && len(docs) > 0 {
			// convert to search.Doc
			sd := make([]search.Doc, 0, len(docs))
			for _, m := range docs {
				doc := search.Doc{
					ID:        str(m["id"]),
					Kind:      str(m["kind"]),
					Text:      str(m["text"]),
					Note:      str(m["note"]),
					CreatedAt: int64(num(m["created_at"])),
					IsFavorite: boolOf(m["is_favorite"]),
				}
				if tags, ok := m["tags"].([]string); ok {
					doc.Tags = tags
				}
				sd = append(sd, doc)
			}
			_ = w.opts.Router.Index(context.Background(), sd)
		}
	}
	if w.opts.OnNewItem != nil {
		w.opts.OnNewItem(it, created)
	}
}

func str(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func num(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case int64:
		return float64(t)
	case int:
		return float64(t)
	default:
		return 0
	}
}

func boolOf(v any) bool {
	b, _ := v.(bool)
	return b
}
