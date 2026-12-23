package plugin

import (
	"fmt"
	"path/filepath"
	"strings"
)

// safeRelPath rejects absolute paths, drive letters, and .. traversal.
func safeRelPath(p string) error {
	p = strings.TrimSpace(p)
	if p == "" {
		return fmt.Errorf("empty path")
	}
	if strings.Contains(p, "\x00") {
		return fmt.Errorf("nul in path")
	}
	// Normalize separators for checks.
	n := strings.ReplaceAll(p, `\`, "/")
	if strings.HasPrefix(n, "/") || strings.HasPrefix(n, `\`) {
		return fmt.Errorf("absolute path not allowed: %q", p)
	}
	if len(n) >= 2 && n[1] == ':' {
		return fmt.Errorf("drive letter not allowed: %q", p)
	}
	if strings.Contains(n, "://") {
		return fmt.Errorf("url not allowed: %q", p)
	}
	for _, seg := range strings.Split(n, "/") {
		if seg == ".." {
			return fmt.Errorf("path traversal not allowed: %q", p)
		}
	}
	return nil
}

// cleanJoin joins root with a safe relative path and ensures result stays under root.
func cleanJoin(root, rel string) (string, error) {
	if err := safeRelPath(rel); err != nil {
		return "", err
	}
	rel = strings.ReplaceAll(rel, `\`, "/")
	full := filepath.Join(root, filepath.FromSlash(rel))
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", err
	}
	if absFull != absRoot && !strings.HasPrefix(absFull, absRoot+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes package root: %q", rel)
	}
	return full, nil
}
