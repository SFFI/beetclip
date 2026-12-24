package plugin

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxZipEntries  = 4096
	maxZipUnpacked = 100 << 20 // 100 MiB total unpacked
	maxEntrySize   = 50 << 20  // 50 MiB single file
)

// UnpackResult holds an unpacked package root and its manifest.
type UnpackResult struct {
	Root     string
	Manifest *Manifest
	// EntryPath is absolute path to the sidecar executable.
	EntryPath string
}

// UnpackZip safely extracts zipPath into destDir (created). It locates
// manifest.json either at package root or under a single top-level folder
// (common when zipping a directory).
func UnpackZip(zipPath, destDir string) (*UnpackResult, error) {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return nil, fmt.Errorf("open zip: %w", err)
	}
	defer r.Close()

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return nil, err
	}

	// First pass: reject unsafe names and measure size.
	var total int64
	names := map[string]*zip.File{}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(f.Name, `\`, "/")
		if name == "" || strings.HasPrefix(name, "/") {
			return nil, fmt.Errorf("unsafe zip entry name %q", f.Name)
		}
		if len(names) >= maxZipEntries {
			return nil, fmt.Errorf("too many zip entries (max %d)", maxZipEntries)
		}
		if err := safeRelPath(name); err != nil {
			return nil, fmt.Errorf("zip entry %q: %w", f.Name, err)
		}
		if f.UncompressedSize64 > maxEntrySize {
			return nil, fmt.Errorf("zip entry %q too large", f.Name)
		}
		total += int64(f.UncompressedSize64)
		if total > maxZipUnpacked {
			return nil, fmt.Errorf("zip unpacked size exceeds %d bytes", maxZipUnpacked)
		}
		names[name] = f
	}

	// Determine package root: prefer zip with manifest at top level.
	root := destDir
	if _, ok := names["manifest.json"]; !ok {
		// single top-level dir containing manifest.json
		prefix, ok := singleTopPrefix(names)
		if !ok {
			return nil, fmt.Errorf("manifest.json not found in package")
		}
		root = filepath.Join(destDir, filepath.FromSlash(prefix))
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return nil, err
	}

	// Track actual written bytes (headers can understate size → zip bomb).
	var written int64
	for _, f := range names {
		rel := strings.ReplaceAll(f.Name, `\`, "/")
		if prefix, ok := topPrefixFor(names); ok && strings.HasPrefix(rel, prefix) {
			rel = strings.TrimPrefix(rel, prefix)
			if rel == "" {
				continue
			}
		}
		target, err := cleanJoin(root, rel)
		if err != nil {
			return nil, fmt.Errorf("entry %q: %w", f.Name, err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return nil, err
		}
		n, err := extractOne(f, target, maxZipUnpacked-written)
		if err != nil {
			return nil, fmt.Errorf("extract %q: %w", f.Name, err)
		}
		written += n
		if written > maxZipUnpacked {
			return nil, fmt.Errorf("zip unpacked size exceeds %d bytes", maxZipUnpacked)
		}
	}

	m, err := LoadManifest(filepath.Join(root, "manifest.json"))
	if err != nil {
		return nil, err
	}
	entryPath, err := cleanJoin(root, m.Entry)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(entryPath)
	if err != nil || st.IsDir() {
		return nil, fmt.Errorf("entry file missing: %s", m.Entry)
	}
	return &UnpackResult{Root: root, Manifest: m, EntryPath: entryPath}, nil
}

func extractOne(f *zip.File, target string, budget int64) (int64, error) {
	if budget <= 0 {
		return 0, fmt.Errorf("zip unpacked size budget exceeded")
	}
	var limit int64 = maxEntrySize
	if budget < limit {
		limit = budget
	}
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return 0, err
	}
	defer out.Close()
	n, err := io.Copy(out, io.LimitReader(rc, limit+1))
	if err != nil {
		return 0, err
	}
	if n > limit {
		return 0, fmt.Errorf("entry too large")
	}
	return n, nil
}

// singleTopPrefix returns "dir/" if all entries share one top-level directory
// and that dir contains manifest.json.
func singleTopPrefix(names map[string]*zip.File) (string, bool) {
	tops := map[string]struct{}{}
	for name := range names {
		i := strings.Index(name, "/")
		if i <= 0 {
			return "", false
		}
		tops[name[:i+1]] = struct{}{}
	}
	if len(tops) != 1 {
		return "", false
	}
	for p := range tops {
		if _, ok := names[p+"manifest.json"]; ok {
			return p, true
		}
	}
	return "", false
}

// topPrefixFor returns the shared top-level prefix when the zip was rooted
// under a single folder (manifest under that folder).
func topPrefixFor(names map[string]*zip.File) (string, bool) {
	return singleTopPrefix(names)
}
