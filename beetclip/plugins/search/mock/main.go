// Command mock is a BeetClip search sidecar speaking JSON-line RPC on stdio.
// It keeps an in-memory inverted index for protocol tests.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/beetclip/beetclip/plugins/search/settings"
)

const pluginName = "mock"

func schema() settings.Schema {
	return settings.Schema{
		Title: "Mock 插件设置",
		Fields: []settings.Field{
			{Key: "note", Label: "备注", Type: "text", Placeholder: "仅用于验证设置弹框", Default: ""},
		},
	}
}

type Doc struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Text       string   `json:"text"`
	Note       string   `json:"note"`
	Tags       []string `json:"tags"`
	CreatedAt  int64    `json:"created_at"`
	IsFavorite bool     `json:"is_favorite"`
}

type request struct {
	ID     int64          `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

type response struct {
	ID     int64           `json:"id"`
	Result any             `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

type index struct {
	mu   sync.RWMutex
	docs map[string]Doc
}

func newIndex() *index { return &index{docs: map[string]Doc{}} }

func (ix *index) upsert(docs []Doc) int {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	n := 0
	for _, d := range docs {
		ix.docs[d.ID] = d
		n++
	}
	return n
}

func (ix *index) remove(ids []string) int {
	ix.mu.Lock()
	defer ix.mu.Unlock()
	n := 0
	for _, id := range ids {
		if _, ok := ix.docs[id]; ok {
			delete(ix.docs, id)
			n++
		}
	}
	return n
}

func (ix *index) search(q string, limit int) ([]map[string]any, int) {
	q = strings.ToLower(strings.TrimSpace(q))
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	type scored struct {
		d Doc
		s float64
	}
	var hits []scored
	for _, d := range ix.docs {
		if q == "" {
			hits = append(hits, scored{d, 1})
			continue
		}
		text := strings.ToLower(d.Text + " " + d.Note + " " + strings.Join(d.Tags, " "))
		if strings.Contains(text, q) {
			s := 1.0
			if strings.Contains(strings.ToLower(d.Text), q) {
				s = 2
			}
			if d.IsFavorite {
				s += 0.5
			}
			hits = append(hits, scored{d, s})
		}
	}
	// sort by score desc, created desc
	for i := 0; i < len(hits); i++ {
		for j := i + 1; j < len(hits); j++ {
			if hits[j].s > hits[i].s || (hits[j].s == hits[i].s && hits[j].d.CreatedAt > hits[i].d.CreatedAt) {
				hits[i], hits[j] = hits[j], hits[i]
			}
		}
	}
	total := len(hits)
	if limit > 0 && len(hits) > limit {
		hits = hits[:limit]
	}
	out := make([]map[string]any, 0, len(hits))
	for _, h := range hits {
		out = append(out, map[string]any{"id": h.d.ID, "score": h.s})
	}
	return out, total
}

func main() {
	ix := newIndex()
	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	w := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(w)

	respond := func(resp response) {
		_ = enc.Encode(resp)
		_ = w.Flush()
	}

	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			respond(response{Error: "bad json"})
			continue
		}
		switch req.Method {
		case "SettingsSchema":
			respond(response{ID: req.ID, Result: schema()})
		case "GetSettings":
			v, err := settings.Load(pluginName, schema())
			if err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			respond(response{ID: req.ID, Result: v})
		case "SetSettings":
			raw, _ := json.Marshal(req.Params["values"])
			var values map[string]string
			_ = json.Unmarshal(raw, &values)
			if err := settings.Save(pluginName, values); err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			respond(response{ID: req.ID, Result: map[string]any{"ok": true}})
		case "Health":
			respond(response{ID: req.ID, Result: map[string]any{
				"ok": true, "version": "beetclip-mock-1", "latency_ms": 0,
			}})
		case "Index":
			raw, _ := json.Marshal(req.Params["docs"])
			var docs []Doc
			_ = json.Unmarshal(raw, &docs)
			n := ix.upsert(docs)
			respond(response{ID: req.ID, Result: map[string]any{"indexed": n}})
		case "Delete":
			raw, _ := json.Marshal(req.Params["ids"])
			var ids []string
			_ = json.Unmarshal(raw, &ids)
			n := ix.remove(ids)
			respond(response{ID: req.ID, Result: map[string]any{"deleted": n}})
		case "Search":
			q, _ := req.Params["query"].(string)
			limit := 50
			if v, ok := req.Params["limit"].(float64); ok && v > 0 {
				limit = int(v)
			}
			hits, total := ix.search(q, limit)
			respond(response{ID: req.ID, Result: map[string]any{"hits": hits, "total": total}})
		default:
			respond(response{ID: req.ID, Error: fmt.Sprintf("unknown method %s", req.Method)})
		}
	}
	_ = time.Now()
}
