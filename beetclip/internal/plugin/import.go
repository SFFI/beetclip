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
	// Package root is where manifest lives (may be tmp/pkg or tmp/pkg/<dir>).
	res.TempRoot = u.Root
	// Keep parent for cleanup if root is nested.
	parent := filepath.Dir(u.Root)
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
	// Store parent temp so CleanupTemp can remove the whole tree.
	res.TempRoot = tmp
	// Prefer package root path for install rename.
	res.pkgRoot = u.Root
	_ = parent
	return res, nil
}

// Install moves a prepared package into PluginsRoot/search/{id} and updates inventory.
// Requires res.Report.AllowInstall().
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
	dest := InstallDir(opts.PluginsRoot, m.ID)
	// Replace existing install of same id.
	if err := os.RemoveAll(dest); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, err
	}
	srcRoot := res.pkgRoot
	if srcRoot == "" {
		srcRoot = res.TempRoot
	}
	// Move package root (contains manifest + entry).
	if err := os.Rename(srcRoot, dest); err != nil {
		// Cross-device fallback: copy.
		if err2 := copyDir(srcRoot, dest); err2 != nil {
			return nil, fmt.Errorf("install: %v / copy: %v", err, err2)
		}
	}
	// Remove outer temp tree.
	_ = os.RemoveAll(res.TempRoot)
	res.TempRoot = ""
	res.pkgRoot = ""

	entryRel := m.EntrySlash()
	absEntry, err := cleanJoin(dest, entryRel)
	if err != nil {
		return nil, err
	}
	// Re-hash after install for inventory integrity.
	sum, err := FileSHA256(absEntry)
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
