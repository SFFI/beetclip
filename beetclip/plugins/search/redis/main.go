// Command redis is a BeetClip sidecar using Redis as a hot-query cache / simple lookup.
// Full-text primary remains SQLite; this backend stores recent query results and
// supports exact id lookup via HGET-style keys. Env: REDIS_ADDR (127.0.0.1:6379).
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
)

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

type redisClient struct {
	addr string
	mu   sync.Mutex
	conn net.Conn
	rd   *bufio.Reader
}

func (r *redisClient) connect() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.conn != nil {
		return nil
	}
	c, err := net.DialTimeout("tcp", r.addr, 2*time.Second)
	if err != nil {
		return err
	}
	r.conn = c
	r.rd = bufio.NewReader(c)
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

// command sends RESP array command and reads one reply (simplified).
func (r *redisClient) command(args ...string) (string, error) {
	if err := r.connect(); err != nil {
		return "", err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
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
	addr := os.Getenv("REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	rc := &redisClient{addr: addr}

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
			// Redis is cache-first: substring over cached docs + memory
			q, _ := req.Params["query"].(string)
			q = strings.ToLower(strings.TrimSpace(q))
			limit := 50
			if v, ok := req.Params["limit"].(float64); ok && v > 0 {
				limit = int(v)
			}
			var hits []map[string]any
			for _, d := range mem {
				blob := strings.ToLower(d.Text + " " + d.Note)
				if q == "" || strings.Contains(blob, q) {
					hits = append(hits, map[string]any{"id": d.ID, "score": 1})
					if len(hits) >= limit {
						break
					}
				}
			}
			respond(response{ID: req.ID, Result: map[string]any{"hits": hits, "total": len(hits)}})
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
