// Command redis is a BeetClip sidecar using Redis as a hot-query cache.
// Settings live in the plugin's own config file.
package main

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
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
			// 连接
			{Key: "addr", Label: "地址", Type: "text", Placeholder: "127.0.0.1:6379", Default: "127.0.0.1:6379"},
			{Key: "username", Label: "用户名", Type: "text", Placeholder: "ACL 用户名，可留空", Default: ""},
			{Key: "password", Label: "密码", Type: "password", Secret: true, Placeholder: "可留空", Default: ""},
			{Key: "db", Label: "数据库编号", Type: "number", Placeholder: "0", Default: "0"},
			// 超时（毫秒）
			{Key: "dial_timeout_ms", Label: "连接超时(ms)", Type: "number", Placeholder: "2000", Default: "2000"},
			{Key: "read_timeout_ms", Label: "读超时(ms)", Type: "number", Placeholder: "3000", Default: "3000"},
			{Key: "write_timeout_ms", Label: "写超时(ms)", Type: "number", Placeholder: "3000", Default: "3000"},
			// TLS
			{Key: "tls", Label: "启用 TLS", Type: "text", Placeholder: "true / false", Default: "false"},
			{Key: "tls_skip_verify", Label: "TLS 跳过证书校验", Type: "text", Placeholder: "true / false（仅测试）", Default: "false"},
			{Key: "tls_server_name", Label: "TLS ServerName", Type: "text", Placeholder: "默认取地址主机名，可留空", Default: ""},
			{Key: "tls_ca_file", Label: "TLS CA 文件路径", Type: "text", Placeholder: "可选，自签 CA 的 pem 路径", Default: ""},
			// 行为
			{Key: "key_prefix", Label: "键前缀", Type: "text", Placeholder: "beetclip:", Default: "beetclip:"},
			{Key: "cache_enabled", Label: "启用缓存写入", Type: "text", Placeholder: "true / false", Default: "true"},
			{Key: "cache_ttl_sec", Label: "缓存 TTL(秒)", Type: "number", Placeholder: "0=不过期", Default: "0"},
			{Key: "max_retries", Label: "失败重试次数", Type: "number", Placeholder: "1", Default: "1"},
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

func parseBool(s string, def bool) bool {
	t := strings.ToLower(strings.TrimSpace(s))
	switch t {
	case "":
		return def
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func parseInt(s string, def int) int {
	t := strings.TrimSpace(s)
	if t == "" {
		return def
	}
	n, err := strconv.Atoi(t)
	if err != nil {
		return def
	}
	return n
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
	addr           string
	username       string
	password       string
	db             int
	dialTimeout    time.Duration
	readTimeout    time.Duration
	writeTimeout   time.Duration
	tls            bool
	tlsSkipVerify  bool
	tlsServerName  string
	tlsCAFile      string
	keyPrefix      string
	cacheEnabled   bool
	cacheTTL       time.Duration
	maxRetries     int
}

type redisClient struct {
	cfg  redisConfig
	mu   sync.Mutex
	conn net.Conn
	rd   *bufio.Reader
}

func configFromValues(vals map[string]string) redisConfig {
	prefix := firstNonEmpty(vals["key_prefix"], "beetclip:")
	if prefix != "" && !strings.HasSuffix(prefix, ":") {
		prefix += ":"
	}
	return redisConfig{
		addr:          firstNonEmpty(vals["addr"], "127.0.0.1:6379"),
		username:      strings.TrimSpace(vals["username"]),
		password:      vals["password"],
		db:            max0(parseInt(vals["db"], 0)),
		dialTimeout:   time.Duration(max0(parseInt(vals["dial_timeout_ms"], 2000))) * time.Millisecond,
		readTimeout:   time.Duration(max0(parseInt(vals["read_timeout_ms"], 3000))) * time.Millisecond,
		writeTimeout:  time.Duration(max0(parseInt(vals["write_timeout_ms"], 3000))) * time.Millisecond,
		tls:           parseBool(vals["tls"], false),
		tlsSkipVerify: parseBool(vals["tls_skip_verify"], false),
		tlsServerName: strings.TrimSpace(vals["tls_server_name"]),
		tlsCAFile:     strings.TrimSpace(vals["tls_ca_file"]),
		keyPrefix:     prefix,
		cacheEnabled:  parseBool(vals["cache_enabled"], true),
		cacheTTL:      time.Duration(max0(parseInt(vals["cache_ttl_sec"], 0))) * time.Second,
		maxRetries:    max0(parseInt(vals["max_retries"], 1)),
	}
}

func max0(n int) int {
	if n < 0 {
		return 0
	}
	return n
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

// dial establishes TCP or TLS with configured timeouts.
func (r *redisClient) dial(cfg redisConfig) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: cfg.dialTimeout}
	if !cfg.tls {
		return dialer.Dial("tcp", cfg.addr)
	}
	tlsCfg := &tls.Config{
		InsecureSkipVerify: cfg.tlsSkipVerify,
		ServerName:         cfg.tlsServerName,
		MinVersion:         tls.VersionTLS12,
	}
	if tlsCfg.ServerName == "" {
		host, _, err := net.SplitHostPort(cfg.addr)
		if err == nil {
			tlsCfg.ServerName = host
		}
	}
	if cfg.tlsCAFile != "" {
		pem, err := os.ReadFile(cfg.tlsCAFile)
		if err != nil {
			return nil, fmt.Errorf("read CA: %w", err)
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("invalid CA file %s", cfg.tlsCAFile)
		}
		tlsCfg.RootCAs = pool
	}
	return tls.DialWithDialer(dialer, "tcp", cfg.addr, tlsCfg)
}

// connect dials (TLS), AUTH + SELECT. Caller must not hold r.mu.
func (r *redisClient) connect() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn != nil {
		return nil
	}
	cfg := r.cfg
	c, err := r.dial(cfg)
	if err != nil {
		return err
	}
	r.conn = c
	r.rd = bufio.NewReader(c)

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
	cfg := r.cfg
	if cfg.writeTimeout > 0 {
		_ = r.conn.SetWriteDeadline(time.Now().Add(cfg.writeTimeout))
	}
	if cfg.readTimeout > 0 {
		_ = r.conn.SetReadDeadline(time.Now().Add(cfg.readTimeout))
	}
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
		r.conn.Close()
		r.conn = nil
		return fmt.Errorf("%s", line[1:])
	}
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

// command sends one RESP command with timeout + limited retry on I/O errors.
func (r *redisClient) command(args ...string) (string, error) {
	var lastErr error
	attempts := r.cfg.maxRetries + 1
	if attempts < 1 {
		attempts = 1
	}
	for i := 0; i < attempts; i++ {
		if err := r.connect(); err != nil {
			lastErr = err
			continue
		}
		r.mu.Lock()
		if r.conn == nil {
			r.mu.Unlock()
			lastErr = fmt.Errorf("not connected")
			continue
		}
		var b strings.Builder
		fmt.Fprintf(&b, "*%d\r\n", len(args))
		for _, a := range args {
			fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
		}
		if _, err := r.conn.Write([]byte(b.String())); err != nil {
			r.conn.Close()
			r.conn = nil
			r.mu.Unlock()
			lastErr = err
			continue
		}
		line, err := r.rd.ReadString('\n')
		if err != nil {
			r.conn.Close()
			r.conn = nil
			r.mu.Unlock()
			lastErr = err
			continue
		}
		line = strings.TrimRight(line, "\r\n")
		if len(line) == 0 {
			r.mu.Unlock()
			lastErr = fmt.Errorf("empty reply")
			continue
		}
		if line[0] == '-' {
			// Redis error (e.g. NOAUTH) — don't retry same command blindly
			msg := line[1:]
			r.mu.Unlock()
			return "", fmt.Errorf("%s", msg)
		}
		if line[0] == '$' {
			n, _ := strconv.Atoi(line[1:])
			if n < 0 {
				r.mu.Unlock()
				return "", nil
			}
			buf := make([]byte, n+2)
			if _, err := readFull(r.rd, buf); err != nil {
				r.conn.Close()
				r.conn = nil
				r.mu.Unlock()
				lastErr = err
				continue
			}
			r.mu.Unlock()
			return string(buf[:n]), nil
		}
		if line[0] == '*' {
			n, _ := strconv.Atoi(line[1:])
			var parts []string
			drainErr := error(nil)
			for j := 0; j < n; j++ {
				hdr, err := r.rd.ReadString('\n')
				if err != nil {
					drainErr = err
					break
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
						drainErr = err
						break
					}
					parts = append(parts, string(buf[:ln]))
				} else {
					parts = append(parts, strings.TrimPrefix(hdr, "+"))
				}
			}
			if drainErr != nil {
				r.conn.Close()
				r.conn = nil
				r.mu.Unlock()
				lastErr = drainErr
				continue
			}
			r.mu.Unlock()
			return strings.Join(parts, "\x00"), nil
		}
		r.mu.Unlock()
		return line, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("redis command failed")
	}
	return "", lastErr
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
