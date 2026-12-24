package main

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"time"
)

func writePanicLog(stage string, r any) {
	dir := filepath.Join(os.TempDir(), "beetclip-logs")
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "panic.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(time.Now().Format(time.RFC3339) + " [" + stage + "] panic: " +
		toString(r) + "\n" + string(debug.Stack()) + "\n---\n")
}

func toString(r any) string {
	switch v := r.(type) {
	case string:
		return v
	case error:
		return v.Error()
	default:
		return "unknown"
	}
}
