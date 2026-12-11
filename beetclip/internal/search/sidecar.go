package search

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
)

// Protocol version for sidecar handshake.
const ProtoVersion = 1

// RPCRequest is a JSON-line request over the sidecar stdio pipe.
type RPCRequest struct {
	ID     int64          `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params,omitempty"`
}

// RPCResponse mirrors the request id.
type RPCResponse struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

// HealthResult matches Health JSON.
type HealthResult struct {
	OK        bool   `json:"ok"`
	Version   string `json:"version,omitempty"`
	LatencyMS int64  `json:"latency_ms"`
	Detail    string `json:"detail,omitempty"`
}

// IndexParams / SearchParams for sidecar methods.
type IndexParams struct {
	Docs []Doc `json:"docs"`
}
type DeleteParams struct {
	IDs []string `json:"ids"`
}
type SearchParams struct {
	Query string `json:"query"`
	Limit int    `json:"limit"`
}
type SearchResult struct {
	Hits  []Hit `json:"hits"`
	Total int   `json:"total"`
}

// Sidecar runs an external search plugin binary and speaks JSON-line RPC on stdio.
type Sidecar struct {
	name string
	path string

	mu      sync.Mutex
	writeMu sync.Mutex
	cmd     *exec.Cmd
	stdin   *os.File
	stdout  *bufio.Scanner
	nextID  atomic.Int64
	pending map[int64]chan RPCResponse
	closed  bool
	done    chan struct{}
}

// DiscoverSidecars finds executables under dir matching known names.
func DiscoverSidecars(dir string) (map[string]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	out := map[string]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		ext := filepath.Ext(name)
		base := name[:len(name)-len(ext)]
		if ext == ".exe" || ext == "" {
			// accept meilisearch, elasticsearch, redis, memcached, mock
			out[base] = filepath.Join(dir, name)
		}
	}
	return out, nil
}

// StartSidecar launches path with extra env and performs Health handshake.
func StartSidecar(ctx context.Context, name, path string, env map[string]string) (*Sidecar, error) {
	cmd := exec.Command(path)
	hideConsole(cmd)
	cmd.Env = append(os.Environ(), "BEETCLIP_SIDECAR=1")
	for k, v := range env {
		if v == "" {
			continue
		}
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", name, err)
	}
	s := &Sidecar{
		name:    name,
		path:    path,
		cmd:     cmd,
		stdin:   stdin.(*os.File),
		stdout:  bufio.NewScanner(stdoutPipe),
		pending: map[int64]chan RPCResponse{},
		done:    make(chan struct{}),
	}
	s.stdout.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	go s.readLoop()

	// Handshake: proto version + Health
	hctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if _, err := s.call(hctx, "Health", map[string]any{"proto": ProtoVersion, "name": name}); err != nil {
		_ = s.Close()
		return nil, fmt.Errorf("handshake %s: %w", name, err)
	}
	return s, nil
}

// CacheOnly reports whether the named backend is cache-only (not full-text).
func CacheOnly(name string) bool {
	switch name {
	case "redis", "memcached":
		return true
	default:
		return false
	}
}

func (s *Sidecar) CacheOnly() bool { return CacheOnly(s.name) }

func (s *Sidecar) readLoop() {
	defer close(s.done)
	for s.stdout.Scan() {
		line := s.stdout.Bytes()
		var resp RPCResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			continue
		}
		s.mu.Lock()
		ch, ok := s.pending[resp.ID]
		if ok {
			delete(s.pending, resp.ID)
		}
		s.mu.Unlock()
		if ok {
			ch <- resp
			close(ch)
		}
	}
	// fail all pending
	s.mu.Lock()
	for id, ch := range s.pending {
		ch <- RPCResponse{ID: id, Error: "sidecar closed"}
		close(ch)
		delete(s.pending, id)
	}
	s.closed = true
	s.mu.Unlock()
}

func (s *Sidecar) call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, fmt.Errorf("sidecar %s closed", s.name)
	}
	id := s.nextID.Add(1)
	ch := make(chan RPCResponse, 1)
	s.pending[id] = ch
	req := RPCRequest{ID: id, Method: method, Params: params}
	buf, err := json.Marshal(req)
	if err != nil {
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, err
	}
	buf = append(buf, '\n')
	stdin := s.stdin
	s.mu.Unlock()

	// Write outside the lock so readLoop can deliver responses concurrently.
	s.writeMu.Lock()
	_, werr := stdin.Write(buf)
	s.writeMu.Unlock()
	if werr != nil {
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, werr
	}

	select {
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.pending, id)
		s.mu.Unlock()
		return nil, ctx.Err()
	case resp := <-ch:
		if resp.Error != "" {
			return nil, fmt.Errorf("%s: %s", method, resp.Error)
		}
		return resp.Result, nil
	}
}

func (s *Sidecar) Name() string { return s.name }

func (s *Sidecar) Health(ctx context.Context) Health {
	start := time.Now()
	raw, err := s.call(ctx, "Health", nil)
	if err != nil {
		return Health{OK: false, Detail: err.Error(), LatencyMS: time.Since(start).Milliseconds()}
	}
	var hr HealthResult
	if err := json.Unmarshal(raw, &hr); err != nil {
		return Health{OK: false, Detail: err.Error()}
	}
	if hr.LatencyMS == 0 {
		hr.LatencyMS = time.Since(start).Milliseconds()
	}
	return Health{OK: hr.OK, Version: hr.Version, LatencyMS: hr.LatencyMS, Detail: hr.Detail}
}

func (s *Sidecar) Index(ctx context.Context, docs []Doc) error {
	_, err := s.call(ctx, "Index", map[string]any{"docs": docs})
	return err
}

func (s *Sidecar) Delete(ctx context.Context, ids []string) error {
	_, err := s.call(ctx, "Delete", map[string]any{"ids": ids})
	return err
}

func (s *Sidecar) Search(ctx context.Context, query string, limit int) (Result, error) {
	if limit <= 0 {
		limit = 50
	}
	raw, err := s.call(ctx, "Search", map[string]any{"query": query, "limit": limit})
	if err != nil {
		return Result{}, err
	}
	var sr SearchResult
	if err := json.Unmarshal(raw, &sr); err != nil {
		return Result{}, err
	}
	return Result{Hits: sr.Hits, Total: sr.Total, Backend: s.name}, nil
}

// Close terminates the sidecar process.
func (s *Sidecar) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	stdin := s.stdin
	cmd := s.cmd
	s.mu.Unlock()
	if stdin != nil {
		_ = stdin.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	}
	return nil
}
