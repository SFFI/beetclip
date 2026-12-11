// Command memcached is a BeetClip sidecar using Memcached strictly as a
// query-result / item cache (KV). It does NOT provide full-text indexing.
// Settings live in the plugin's own config file.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/beetclip/beetclip/plugins/search/settings"
)

const pluginName = "memcached"

func schema() settings.Schema {
	return settings.Schema{
		Title: "Memcached 缓存设置",
		Fields: []settings.Field{
			{Key: "addr", Label: "地址", Type: "text", Placeholder: "127.0.0.1:11211", Default: "127.0.0.1:11211"},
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

type memcached struct {
	addr string
	mu   sync.Mutex
	conn net.Conn
	rd   *bufio.Reader
}

func (m *memcached) ensure() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.conn != nil {
		return nil
	}
	c, err := net.DialTimeout("tcp", m.addr, 2*time.Second)
	if err != nil {
		return err
	}
	m.conn = c
	m.rd = bufio.NewReader(c)
	return nil
}

func (m *memcached) set(key, val string, ttl int) error {
	if err := m.ensure(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	cmd := fmt.Sprintf("set %s 0 %d %d\r\n%s\r\n", key, ttl, len(val), val)
	if _, err := m.conn.Write([]byte(cmd)); err != nil {
		m.conn.Close()
		m.conn = nil
		return err
	}
	line, err := m.rd.ReadString('\n')
	if err != nil {
		m.conn.Close()
		m.conn = nil
		return err
	}
	if !strings.HasPrefix(line, "STORED") {
		return fmt.Errorf("set: %s", strings.TrimSpace(line))
	}
	return nil
}

func (m *memcached) get(key string) (string, bool, error) {
	if err := m.ensure(); err != nil {
		return "", false, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.conn.Write([]byte("get " + key + "\r\n")); err != nil {
		m.conn.Close()
		m.conn = nil
		return "", false, err
	}
	line, err := m.rd.ReadString('\n')
	if err != nil {
		return "", false, err
	}
	line = strings.TrimRight(line, "\r\n")
	if strings.HasPrefix(line, "END") {
		return "", false, nil
	}
	if !strings.HasPrefix(line, "VALUE ") {
		return "", false, fmt.Errorf("get: %s", line)
	}
	// VALUE key flags bytes [cas]
	parts := strings.Fields(line)
	if len(parts) < 4 {
		return "", false, fmt.Errorf("bad value header")
	}
	var n int
	fmt.Sscanf(parts[3], "%d", &n)
	buf := make([]byte, n+2)
	if _, err := readFull(m.rd, buf); err != nil {
		return "", false, err
	}
	// trailing END
	_, _ = m.rd.ReadString('\n')
	return string(buf[:n]), true, nil
}

func readFull(r *bufio.Reader, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := r.Read(buf[total:])
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func main() {
	vals, _ := settings.Load(pluginName, schema())
	if v := os.Getenv("MEMCACHED_ADDR"); v != "" {
		vals["addr"] = v
	}
	addr := firstNonEmpty(vals["addr"], "127.0.0.1:11211")
	mc := &memcached{addr: addr}
	mem := map[string]Doc{} // fallback if memcached down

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
			mc.mu.Lock()
			if mc.conn != nil {
				mc.conn.Close()
				mc.conn = nil
			}
			mc.addr = firstNonEmpty(values["addr"], "127.0.0.1:11211")
			mc.mu.Unlock()
			respond(response{ID: req.ID, Result: map[string]any{"ok": true}})
		case "Health":
			err := mc.set("beetclip:ping", "1", 10)
			ok := err == nil
			// not full-text — document in detail
			detail := errText(err)
			if ok {
				detail = "cache-only backend; no full-text index"
			}
			respond(response{ID: req.ID, Result: map[string]any{
				"ok": ok, "version": "beetclip-memcached", "detail": detail,
			}})
		case "Index":
			// store items as KV cache only
			raw, _ := json.Marshal(req.Params["docs"])
			var docs []Doc
			_ = json.Unmarshal(raw, &docs)
			n := 0
			for _, d := range docs {
				mem[d.ID] = d
				b, _ := json.Marshal(d)
				if err := mc.set("beetclip:item:"+d.ID, string(b), 3600); err == nil {
					n++
				} else {
					n++ // counted in mem fallback
				}
			}
			respond(response{ID: req.ID, Result: map[string]any{"indexed": n, "mode": "cache"}})
		case "Delete":
			raw, _ := json.Marshal(req.Params["ids"])
			var ids []string
			_ = json.Unmarshal(raw, &ids)
			for _, id := range ids {
				delete(mem, id)
			}
			respond(response{ID: req.ID, Result: map[string]any{"deleted": len(ids)}})
		case "Search":
			// Cache-only: refuse full-text so Router always falls back to local FTS.
			respond(response{ID: req.ID, Error: "memcached is cache-only; use local FTS for search"})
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
