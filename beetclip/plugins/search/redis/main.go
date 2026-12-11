// Command redis is a BeetClip sidecar using Redis as a hot-query cache.
// Settings live in the plugin's own config file.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/beetclip/beetclip/plugins/search/settings"
)

const pluginName = "redis"

func schema() settings.Schema {
	return settings.Schema{
		Title: "Redis 缓存设置",
		Fields: []settings.Field{
			{Key: "addr", Label: "地址", Type: "text", Placeholder: "127.0.0.1:6379", Default: "127.0.0.1:6379"},
			{Key: "username", Label: "用户名", Type: "text", Placeholder: "ACL 用户名，可留空（传统 requirepass）", Default: ""},
			{Key: "password", Label: "密码", Type: "password", Secret: true, Placeholder: "可留空", Default: ""},
			{Key: "db", Label: "数据库编号", Type: "number", Placeholder: "0", Default: "0"},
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

type redisConfig struct {
	addr     string
	username string
	password string
	db       int
}

type redisClient struct {
	cfg  redisConfig
	mu   sync.Mutex
	conn net.Conn
	rd   *bufio.Reader
}

func configFromValues(vals map[string]string) redisConfig {
	cfg := redisConfig{
		addr:     firstNonEmpty(vals["addr"], "127.0.0.1:6379"),
		username: strings.TrimSpace(vals["username"]),
		password: vals["password"], // allow spaces in password; only trim key presence
	}
	db := 0
	if s := strings.TrimSpace(vals["db"]); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n >= 0 {
			db = n
		}
	}
	cfg.db = db
	return cfg
}

func (r *redisClient) applyConfig(cfg redisConfig) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cfg = cfg
	if r.conn != nil {
		r.conn.Close()
		r.conn = nil
		r.rd = nil
	}
}

// connect dials and, when needed, AUTH + SELECT. Caller must not hold r.mu.
func (r *redisClient) connect() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn != nil {
		return nil
	}
	cfg := r.cfg
	c, err := net.DialTimeout("tcp", cfg.addr, 2*time.Second)
	if err != nil {
		return err
	}
	r.conn = c
	r.rd = bufio.NewReader(c)

	// AUTH: Redis 6+ ACL (user+pass) or classic requirepass (pass only).
	if cfg.password != "" {
		var authArgs []string
		if cfg.username != "" {
			authArgs = []string{"AUTH", cfg.username, cfg.password}
		} else {
			authArgs = []string{"AUTH", cfg.password}
		}
		if err := r.sendLocked(authArgs...); err != nil {
			r.conn.Close()
			r.conn = nil
			r.rd = nil
			return fmt.Errorf("AUTH: %w", err)
		}
	}
	// SELECT db (skip 0 — already default)
	if cfg.db > 0 {
		if err := r.sendLocked("SELECT", strconv.Itoa(cfg.db)); err != nil {
			r.conn.Close()
			r.conn = nil
			r.rd = nil
			return fmt.Errorf("SELECT: %w", err)
		}
	}
	return nil
}

func (r *redisClient) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn != nil {
		r.conn.Close()
		r.conn = nil
	}
}

// sendLocked writes one command and reads one reply. Caller must hold r.mu
// and r.conn/r.rd must be set.
func (r *redisClient) sendLocked(args ...string) error {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := r.conn.Write([]byte(b.String())); err != nil {
		r.conn.Close()
		r.conn = nil
		return err
	}
	line, err := r.rd.ReadString('\n')
	if err != nil {
		r.conn.Close()
		r.conn = nil
		return err
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return fmt.Errorf("empty reply")
	}
	if line[0] == '-' {
		// drop bad connection so next command re-auths
		r.conn.Close()
		r.conn = nil
		return fmt.Errorf("%s", line[1:])
	}
	// consume bulk payload if any so the stream stays aligned
	if line[0] == '$' {
		n, _ := strconv.Atoi(line[1:])
		if n >= 0 {
			buf := make([]byte, n+2)
			if _, err := readFull(r.rd, buf); err != nil {
				r.conn.Close()
				r.conn = nil
				return err
			}
		}
	} else if line[0] == '*' {
		n, _ := strconv.Atoi(line[1:])
		for i := 0; i < n; i++ {
			hdr, err := r.rd.ReadString('\n')
			if err != nil {
				r.conn.Close()
				r.conn = nil
				return err
			}
			hdr = strings.TrimRight(hdr, "\r\n")
			if strings.HasPrefix(hdr, "$") {
				ln, _ := strconv.Atoi(hdr[1:])
				if ln >= 0 {
					buf := make([]byte, ln+2)
					if _, err := readFull(r.rd, buf); err != nil {
						r.conn.Close()
						r.conn = nil
						return err
					}
				}
			}
		}
	}
	return nil
}

// command sends RESP array command and reads one reply (simplified).
func (r *redisClient) command(args ...string) (string, error) {
	if err := r.connect(); err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn == nil {
		return "", fmt.Errorf("not connected")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := r.conn.Write([]byte(b.String())); err != nil {
		r.conn.Close()
		r.conn = nil
		return "", err
	}
	// read one line reply (enough for +OK / -ERR / $n / :n bulk handled minimally)
	line, err := r.rd.ReadString('\n')
	if err != nil {
		r.conn.Close()
		r.conn = nil
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if len(line) == 0 {
		return "", fmt.Errorf("empty reply")
	}
	switch line[0] {
	case '+', ':':
		return line[1:], nil
	case '-':
		return "", fmt.Errorf("%s", line[1:])
	case '$':
		n, _ := strconv.Atoi(line[1:])
		if n < 0 {
			return "", nil
		}
		buf := make([]byte, n+2)
		if _, err := readFull(r.rd, buf); err != nil {
			return "", err
		}
		return string(buf[:n]), nil
	case '*':
		// multi-bulk: drain simple nested for our use (usually *0 or *n of bulk)
		n, _ := strconv.Atoi(line[1:])
		var parts []string
		for i := 0; i < n; i++ {
			hdr, err := r.rd.ReadString('\n')
			if err != nil {
				return "", err
			}
			hdr = strings.TrimRight(hdr, "\r\n")
			if strings.HasPrefix(hdr, "$") {
				ln, _ := strconv.Atoi(hdr[1:])
				if ln < 0 {
					parts = append(parts, "")
					continue
				}
				buf := make([]byte, ln+2)
				if _, err := readFull(r.rd, buf); err != nil {
					return "", err
				}
				parts = append(parts, string(buf[:ln]))
			} else {
				parts = append(parts, strings.TrimPrefix(hdr, "+"))
			}
		}
		return strings.Join(parts, "\x00"), nil
	default:
		return line, nil
	}
}

func readFull(r *bufio.Reader, buf []byte) (int, error) {
	n := 0
	for n < len(buf) {
		m, err := r.Read(buf[n:])
		if err != nil {
			return n, err
		}
		n += m
	}
	return n, nil
}

func main() {
	vals, _ := settings.Load(pluginName, schema())
	if v := os.Getenv("REDIS_ADDR"); v != "" {
		vals["addr"] = v
	}
	if v := os.Getenv("REDIS_USERNAME"); v != "" {
		vals["username"] = v
	}
	if v := os.Getenv("REDIS_PASSWORD"); v != "" {
		vals["password"] = v
	}
	if v := os.Getenv("REDIS_DB"); v != "" {
		vals["db"] = v
	}
	rc := &redisClient{cfg: configFromValues(vals)}

	sc := bufio.NewScanner(os.Stdin)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	w := bufio.NewWriter(os.Stdout)
	enc := json.NewEncoder(w)
	respond := func(resp response) {
		_ = enc.Encode(resp)
		_ = w.Flush()
	}

	// in-memory fallback for docs when redis offline — still implements protocol
	mem := map[string]Doc{}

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
			rc.applyConfig(configFromValues(values))
			respond(response{ID: req.ID, Result: map[string]any{"ok": true}})
		case "Health":
			_, err := rc.command("PING")
			respond(response{ID: req.ID, Result: map[string]any{
				"ok": err == nil, "version": "beetclip-redis", "detail": errText(err),
			}})
		case "Index":
			raw, _ := json.Marshal(req.Params["docs"])
			var docs []Doc
			_ = json.Unmarshal(raw, &docs)
			n := 0
			for _, d := range docs {
				mem[d.ID] = d
				b, _ := json.Marshal(d)
				// best-effort cache write
				_, _ = rc.command("SET", "beetclip:item:"+d.ID, string(b))
				n++
			}
			respond(response{ID: req.ID, Result: map[string]any{"indexed": n}})
		case "Delete":
			raw, _ := json.Marshal(req.Params["ids"])
			var ids []string
			_ = json.Unmarshal(raw, &ids)
			for _, id := range ids {
				delete(mem, id)
				_, _ = rc.command("DEL", "beetclip:item:"+id)
			}
			respond(response{ID: req.ID, Result: map[string]any{"deleted": len(ids)}})
		case "Search":
			// Cache-only for v1: Router always uses local FTS for full-text.
			// Still accept the method for protocol compatibility.
			respond(response{ID: req.ID, Error: "redis sidecar is cache-only; use local FTS for search"})
		default:
			respond(response{ID: req.ID, Error: "unknown method"})
		}
	}
	rc.close()
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
