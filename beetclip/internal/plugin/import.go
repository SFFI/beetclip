package plugin

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ImportOptions configures ImportZip.
type ImportOptions struct {
	// PluginsRoot is typically {UserData}/plugins (contains search/ and imported.json).
	PluginsRoot string
	// HostProto is search.ProtoVersion from the host.
	HostProto int
	// ScanDefender runs best-effort AV scan when non-nil; nil skips defender.
	ScanDefender *DefenderScanner
	// TempDir parent for unpack; defaults to os.TempDir().
	TempDir string
}

// ImportResult is the outcome of a scan+install attempt.
type ImportResult struct {
	Report     *ScanReport
	Installed  bool
	InstalledP *InstalledPlugin
	// TempRoot is the outer temp directory (cleaned up after install/cancel).
	TempRoot string
	// pkgRoot is the unpacked package directory (manifest parent).
	pkgRoot string
	Err     error
}

// InstallDir returns the destination directory for plugin id.
func InstallDir(pluginsRoot, id string) string {
	return filepath.Join(pluginsRoot, "search", id)
}

// PrepareZip unpacks and scans zipPath. Does not install. Caller must Cleanup temp
// if not installing.
func PrepareZip(zipPath string, opts ImportOptions) (*ImportResult, error) {
	if opts.PluginsRoot == "" {
		return nil, fmt.Errorf("PluginsRoot required")
	}
	if opts.HostProto <= 0 {
		opts.HostProto = 1
	}
	tmpParent := opts.TempDir
	if tmpParent == "" {
		tmpParent = os.TempDir()
	}
	tmp, err := os.MkdirTemp(tmpParent, "beetclip-plugin-*")
	if err != nil {
		return nil, err
	}
	res := &ImportResult{TempRoot: tmp}

	u, err := UnpackZip(zipPath, filepath.Join(tmp, "pkg"))
	if err != nil {
		res.Report = &ScanReport{Level: LevelFail, Checks: []Check{{
			ID: "unpack", Level: LevelFail, Message: err.Error(),
		}}}
		res.Err = err
		_ = os.RemoveAll(tmp)
		res.TempRoot = ""
		return res, nil
	}
	rep := StaticScan(u, opts.HostProto)
	if opts.ScanDefender != nil && rep.AllowInstall() {
		rep.Defender = ScanEntry(u.EntryPath, opts.ScanDefender)
		if rep.Defender != nil && rep.Defender.Status == DefenderThreat {
			rep.Level = LevelFail
			rep.add("defender", LevelFail, "Windows Defender reported a threat")
		} else if rep.Defender != nil && rep.Defender.Status == DefenderClean {
			rep.add("defender", LevelPass, "Windows Defender: clean")
		} else if rep.Defender != nil {
			rep.add("defender", LevelWarn, "Windows Defender: "+rep.Defender.Status)
		}
	} else if opts.ScanDefender == nil {
		rep.Defender = &DefenderResult{Status: DefenderSkipped, Detail: "scan not requested"}
	}
	res.Report = rep
	res.Err = nil
	res.TempRoot = tmp
	res.pkgRoot = u.Root
	return res, nil
}

// Install stages the package under a sibling temp path, verifies the entry
// hash, then swaps it into place so a failed install never deletes the prior
// directory before the new tree is ready.
func Install(res *ImportResult, opts ImportOptions) (*InstalledPlugin, error) {
	if res == nil || res.Report == nil || res.InstalledP != nil {
		return nil, fmt.Errorf("invalid import result")
	}
	if !res.Report.AllowInstall() {
		return nil, fmt.Errorf("security scan did not pass")
	}
	m := res.Report.Manifest
	if m == nil {
		return nil, fmt.Errorf("manifest missing")
	}
	if ReservedID(m.ID) {
		return nil, fmt.Errorf("id %q is reserved", m.ID)
	}

	srcRoot := res.pkgRoot
	if srcRoot == "" {
		srcRoot = res.TempRoot
	}
	dest := InstallDir(opts.PluginsRoot, m.ID)
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, err
	}

	// Stage next to dest (same volume → rename is atomic-ish).
	staging, err := os.MkdirTemp(parent, "."+m.ID+".new-*")
	if err != nil {
		return nil, err
	}
	// staging is empty dir; move package contents into staging/pkg then
	// use staging as final root by renaming staging itself after fill.
	// Simpler: copy tree into staging (staging becomes the package root).
	if err := copyDir(srcRoot, staging); err != nil {
		_ = os.RemoveAll(staging)
		return nil, fmt.Errorf("stage: %w", err)
	}

	entryRel := m.EntrySlash()
	stagedEntry, err := cleanJoin(staging, entryRel)
	if err != nil {
		_ = os.RemoveAll(staging)
		return nil, err
	}
	sum, err := FileSHA256(stagedEntry)
	if err != nil {
		_ = os.RemoveAll(staging)
		return nil, err
	}
	if !stringsEqualFold(sum, m.SHA256) {
		_ = os.RemoveAll(staging)
		return nil, fmt.Errorf("staged entry sha256 mismatch")
	}

	// Swap: move old aside only after staging is complete.
	oldBackup := ""
	if _, err := os.Stat(dest); err == nil {
		oldBackup = dest + fmt.Sprintf(".old-%d", time.Now().UnixNano())
		if err := os.Rename(dest, oldBackup); err != nil {
			_ = os.RemoveAll(staging)
			return nil, fmt.Errorf("backup existing: %w", err)
		}
	}
	if err := os.Rename(staging, dest); err != nil {
		// Cross-device fallback: copy staging → dest, then remove staging.
		if err2 := copyDir(staging, dest); err2 != nil {
			// Restore backup if we moved it away.
			if oldBackup != "" {
				_ = os.RemoveAll(dest)
				_ = os.Rename(oldBackup, dest)
			}
			_ = os.RemoveAll(staging)
			return nil, fmt.Errorf("install: %v / copy: %v", err, err2)
		}
		_ = os.RemoveAll(staging)
	}
	// Success: drop backup and outer temp.
	if oldBackup != "" {
		_ = os.RemoveAll(oldBackup)
	}
	_ = os.RemoveAll(res.TempRoot)
	res.TempRoot = ""
	res.pkgRoot = ""

	absEntry, err := cleanJoin(dest, entryRel)
	if err != nil {
		return nil, err
	}
	// Re-hash after install for inventory integrity.
	sum, err = FileSHA256(absEntry)
	if err != nil {
		return nil, err
	}
	rec := InstalledPlugin{
		ID:          m.ID,
		Name:        m.Name,
		Version:     m.Version,
		Proto:       m.Proto,
		EntryRel:    entryRel,
		Dir:         dest,
		SHA256:      sum,
		InstalledAt: time.Now().UTC(),
		Source:      "import",
	}
	inv, err := LoadInventory(opts.PluginsRoot)
	if err != nil {
		return nil, err
	}
	inv.Upsert(rec)
	if err := SaveInventory(opts.PluginsRoot, inv); err != nil {
		return nil, err
	}
	res.Installed = true
	res.InstalledP = &rec
	return &rec, nil
}

func stringsEqualFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if 'A' <= ca && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if 'A' <= cb && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}

// Uninstall removes an imported plugin and inventory entry. Returns error if
// id is not in inventory (built-ins are not managed here).
func Uninstall(pluginsRoot, id string) error {
	inv, err := LoadInventory(pluginsRoot)
	if err != nil {
		return err
	}
	rec, ok := inv.Get(id)
	if !ok {
		return fmt.Errorf("plugin %q is not an imported plugin", id)
	}
	if err := os.RemoveAll(rec.Dir); err != nil {
		return err
	}
	inv.Remove(id)
	return SaveInventory(pluginsRoot, inv)
}

// CleanupTemp removes unpack temp if still present.
func CleanupTemp(res *ImportResult) {
	if res == nil {
		return
	}
	if res.TempRoot != "" {
		_ = os.RemoveAll(res.TempRoot)
		res.TempRoot = ""
	}
	res.pkgRoot = ""
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o755)
	})
}
