// Command elasticsearch is a BeetClip sidecar bridging to Elasticsearch REST API.
// Settings live in the plugin's own config file.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/beetclip/beetclip/plugins/search/settings"
)

const indexName = "beetclip"
const pluginName = "elasticsearch"

func schema() settings.Schema {
	return settings.Schema{
		Title: "Elasticsearch 设置",
		Fields: []settings.Field{
			{Key: "url", Label: "服务地址", Type: "url", Placeholder: "http://127.0.0.1:9200", Default: "http://127.0.0.1:9200"},
			{Key: "api_key", Label: "API Key", Type: "password", Secret: true, Placeholder: "可选"},
		},
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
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
		req.Header.Set("Authorization", "ApiKey "+c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("es %s: %s", resp.Status, string(data))
	}
	return data, nil
}

func (c *client) ensure() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.ready {
		return nil
	}
	mapping := map[string]any{
		"mappings": map[string]any{
			"properties": map[string]any{
				"text":   map[string]any{"type": "text"},
				"note":   map[string]any{"type": "text"},
				"id":     map[string]any{"type": "keyword"},
				"kind":   map[string]any{"type": "keyword"},
			},
		},
	}
	_, _ = c.do(http.MethodPut, "/"+indexName, mapping)
	c.ready = true
	return nil
}

func main() {
	vals, _ := settings.Load(pluginName, schema())
	if v := os.Getenv("ES_URL"); v != "" {
		vals["url"] = v
	}
	if v := os.Getenv("ES_API_KEY"); v != "" {
		vals["api_key"] = v
	}
	c := &client{
		base: firstNonEmpty(vals["url"], "http://127.0.0.1:9200"),
		key:  vals["api_key"],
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
			c.base = firstNonEmpty(values["url"], "http://127.0.0.1:9200")
			c.key = values["api_key"]
			c.ready = false
			c.mu.Unlock()
			respond(response{ID: req.ID, Result: map[string]any{"ok": true}})
		case "Health":
			_, err := c.do(http.MethodGet, "/_cluster/health", nil)
			respond(response{ID: req.ID, Result: map[string]any{
				"ok": err == nil, "version": "beetclip-es", "detail": errText(err),
			}})
		case "Index":
			_ = c.ensure()
			raw, _ := json.Marshal(req.Params["docs"])
			var docs []Doc
			_ = json.Unmarshal(raw, &docs)
			var buf bytes.Buffer
			for _, d := range docs {
				meta := map[string]any{"index": map[string]any{"_index": indexName, "_id": d.ID}}
				mb, _ := json.Marshal(meta)
				buf.Write(mb)
				buf.WriteByte('\n')
				db, _ := json.Marshal(d)
				buf.Write(db)
				buf.WriteByte('\n')
			}
			req2, _ := http.NewRequest(http.MethodPost, strings.TrimRight(c.base, "/")+"/_bulk", bytes.NewReader(buf.Bytes()))
			req2.Header.Set("Content-Type", "application/x-ndjson")
			if c.key != "" {
				req2.Header.Set("Authorization", "ApiKey "+c.key)
			}
			resp, err2 := c.http.Do(req2)
			if err2 != nil {
				respond(response{ID: req.ID, Error: err2.Error()})
				continue
			}
			resp.Body.Close()
			if resp.StatusCode >= 400 {
				respond(response{ID: req.ID, Error: resp.Status})
				continue
			}
			respond(response{ID: req.ID, Result: map[string]any{"indexed": len(docs)}})
		case "Delete":
			raw, _ := json.Marshal(req.Params["ids"])
			var ids []string
			_ = json.Unmarshal(raw, &ids)
			var buf bytes.Buffer
			for _, id := range ids {
				meta := map[string]any{"delete": map[string]any{"_index": indexName, "_id": id}}
				mb, _ := json.Marshal(meta)
				buf.Write(mb)
				buf.WriteByte('\n')
			}
			req2, _ := http.NewRequest(http.MethodPost, strings.TrimRight(c.base, "/")+"/_bulk", bytes.NewReader(buf.Bytes()))
			req2.Header.Set("Content-Type", "application/x-ndjson")
			if c.key != "" {
				req2.Header.Set("Authorization", "ApiKey "+c.key)
			}
			resp, err := c.http.Do(req2)
			if err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			resp.Body.Close()
			respond(response{ID: req.ID, Result: map[string]any{"deleted": len(ids)}})
		case "Search":
			q, _ := req.Params["query"].(string)
			limit := 50
			if v, ok := req.Params["limit"].(float64); ok && v > 0 {
				limit = int(v)
			}
			body := map[string]any{
				"size": limit,
				"query": map[string]any{
					"multi_match": map[string]any{
						"query":  q,
						"fields": []string{"text", "note"},
					},
				},
			}
			data, err := c.do(http.MethodPost, "/"+indexName+"/_search", body)
			if err != nil {
				respond(response{ID: req.ID, Error: err.Error()})
				continue
			}
			var parsed struct {
				Hits struct {
					Total struct {
						Value int `json:"value"`
					} `json:"total"`
					Hits []struct {
						Source Doc `json:"_source"`
					} `json:"hits"`
				} `json:"hits"`
			}
			_ = json.Unmarshal(data, &parsed)
			hits := make([]map[string]any, 0, len(parsed.Hits.Hits))
			for _, h := range parsed.Hits.Hits {
				hits = append(hits, map[string]any{"id": h.Source.ID, "score": 1})
			}
			respond(response{ID: req.ID, Result: map[string]any{"hits": hits, "total": parsed.Hits.Total.Value}})
		default:
			respond(response{ID: req.ID, Error: "unknown method"})
		}
	}
	_ = url.Values{}
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
