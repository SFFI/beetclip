// Command meilisearch is a BeetClip sidecar that bridges to a Meilisearch HTTP API.
// Settings live in the plugin's own config file (see plugins/search/settings).
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/beetclip/beetclip/plugins/search/settings"
)

const indexUID = "beetclip"
const pluginName = "meilisearch"

func schema() settings.Schema {
	return settings.Schema{
		Title: "Meilisearch 设置",
		Fields: []settings.Field{
			{Key: "url", Label: "服务地址", Type: "url", Placeholder: "http://127.0.0.1:7700", Default: "http://127.0.0.1:7700"},
			{Key: "key", Label: "API Key / Master Key", Type: "password", Secret: true, Placeholder: "留空表示未开启鉴权"},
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
	ID     int64 `json:"id"`
	Result any   `json:"result,omitempty"`
	Error  string `json:"error,omitempty"`
}

type client struct {
	base string
	key  string
	http *http.Client
	mu   sync.Mutex
	ready bool
}

func (c *client) do(method, path string, body any) ([]byte, error) {
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, strings.TrimRight(c.base, "/")+path, rdr)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("meili %s: %s", resp.Status, string(data))
	}
	return data, nil
}

func (c *client) ensure() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ready {
		return nil
	}
	// create index if needed
	_, _ = c.do(http.MethodPost, "/indexes", map[string]any{"uid": indexUID, "primaryKey": "id"})
	// wait briefly for task
	time.Sleep(100 * time.Millisecond)
	c.ready = true
	return nil
}

func main() {
	sc0 := schema()
	vals, _ := settings.Load(pluginName, sc0)
	// env overrides for advanced use
	if v := os.Getenv("MEILI_URL"); v != "" {
		vals["url"] = v
	}
	if v := os.Getenv("MEILI_KEY"); v != "" {
		vals["key"] = v
	}
	c := &client{
		base: firstNonEmpty(vals["url"], "http://127.0.0.1:7700"),
		key:  vals["key"],
		http: &http.Client{Timeout: 5 * time.Second},
	}

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	w := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(w)
	respond := func(resp response) {
		_ = enc.Encode(resp)
		_ = w.Flush()
	}

	for sc.Scan() {
		var req request
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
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
			c.mu.Lock()
			c.base = firstNonEmpty(values["url"], "http://127.0.0.1:7700")
			c.key = values["key"]
			c.ready = false
			c.mu.Unlock()
			respond(response{ID: req.ID, Result: map[string]any{"ok": true}})
		case "Health":
			_, err := c.do(http.MethodGet, "/health", nil)
			respond(response{ID: req.ID, Result: map[string]any{
				"ok": err == nil, "version": "beetclip-meili", "detail": errText(err),
			}})
		case "Index":
			if err := c.ensure(); err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			raw, _ := json.Marshal(req.Params["docs"])
			var docs []Doc
			_ = json.Unmarshal(raw, &docs)
			// meili wants primary key field "id"
			_, err := c.do(http.MethodPost, "/indexes/"+indexUID+"/documents", docs)
			if err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			respond(response{ID: req.ID, Result: map[string]any{"indexed": len(docs)}})
		case "Delete":
			raw, _ := json.Marshal(req.Params["ids"])
			var ids []string
			_ = json.Unmarshal(raw, &ids)
			_, err := c.do(http.MethodPost, "/indexes/"+indexUID+"/documents/delete-batch", ids)
			if err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			respond(response{ID: req.ID, Result: map[string]any{"deleted": len(ids)}})
		case "Search":
			q, _ := req.Params["query"].(string)
			limit := 50
			if v, ok := req.Params["limit"].(float64); ok && v > 0 {
				limit = int(v)
			}
			body := map[string]any{"q": q, "limit": limit}
			data, err := c.do(http.MethodPost, "/indexes/"+indexUID+"/search", body)
			if err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			var parsed struct {
				Hits []map[string]any `json:"hits"`
				EstimatedTotalHits int `json:"estimatedTotalHits"`
			}
			_ = json.Unmarshal(data, &parsed)
			hits := make([]map[string]any, 0, len(parsed.Hits))
			for _, h := range parsed.Hits {
				id, _ := h["id"].(string)
				hits = append(hits, map[string]any{"id": id, "score": 1})
			}
			total := parsed.EstimatedTotalHits
			if total == 0 {
				total = len(hits)
			}
			respond(response{ID: req.ID, Result: map[string]any{"hits": hits, "total": total}})
		default:
			respond(response{ID: req.ID, Error: "unknown method"})
		}
	}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
