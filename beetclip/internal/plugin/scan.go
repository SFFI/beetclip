package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Check levels for ScanReport items.
const (
	LevelPass = "pass"
	LevelWarn = "warn"
	LevelFail = "fail"
	LevelInfo = "info"
)

// Check is one security/structure check outcome.
type Check struct {
	ID      string `json:"id"`
	Level   string `json:"level"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

// DefenderStatus is best-effort AV scan outcome.
const (
	DefenderClean       = "clean"
	DefenderThreat      = "threat"
	DefenderUnavailable = "unavailable"
	DefenderError       = "error"
	DefenderSkipped     = "skipped"
)

// DefenderResult reports optional Microsoft Defender scan.
type DefenderResult struct {
	Status string `json:"status"`
	Detail string `json:"detail,omitempty"`
}

// ScanReport aggregates static (+ optional defender) results.
type ScanReport struct {
	Level    string          `json:"level"` // pass | warn | fail
	Checks   []Check         `json:"checks"`
	Defender *DefenderResult `json:"defender,omitempty"`
	Manifest *Manifest       `json:"manifest,omitempty"`
}

func (r *ScanReport) add(id, level, msg string) {
	r.Checks = append(r.Checks, Check{ID: id, Level: level, Message: msg})
	if level == LevelFail {
		r.Level = LevelFail
	} else if level == LevelWarn && r.Level != LevelFail {
		r.Level = LevelWarn
	}
}

// AllowInstall reports whether install may proceed (no fail; defender not threat).
func (r *ScanReport) AllowInstall() bool {
	if r == nil || r.Level == LevelFail {
		return false
	}
	if r.Defender != nil && r.Defender.Status == DefenderThreat {
		return false
	}
	return true
}

// StaticScan validates an unpacked package (structure + hash). Does not run defender.
func StaticScan(u *UnpackResult, hostProto int) *ScanReport {
	r := &ScanReport{Level: LevelPass}
	if u == nil || u.Manifest == nil {
		r.add("manifest", LevelFail, "manifest missing")
		return r
	}
	m := u.Manifest
	r.Manifest = m

	if err := m.Validate(); err != nil {
		r.add("manifest", LevelFail, "invalid manifest: "+err.Error())
		return r
	}
	r.add("manifest", LevelPass, "manifest ok")

	if m.Proto > hostProto {
		r.add("proto", LevelFail, fmt.Sprintf("plugin proto %d > host %d", m.Proto, hostProto))
	} else {
		r.add("proto", LevelPass, fmt.Sprintf("proto %d ≤ host %d", m.Proto, hostProto))
	}

	// Path safety re-checks on disk layout.
	if err := safeRelPath(m.Entry); err != nil {
		r.add("path", LevelFail, err.Error())
	} else {
		r.add("path", LevelPass, "entry path safe")
	}

	st, err := os.Stat(u.EntryPath)
	if err != nil || st.IsDir() {
		r.add("entry", LevelFail, "entry file missing or not a regular file")
		return r
	}
	if !looksLikePE(m.Entry) {
		r.add("entry_ext", LevelFail, "entry must be .exe on Windows")
	} else {
		r.add("entry_ext", LevelPass, "entry is .exe")
	}

	sum, err := FileSHA256(u.EntryPath)
	if err != nil {
		r.add("sha256", LevelFail, "cannot hash entry: "+err.Error())
	} else if !strings.EqualFold(sum, m.SHA256) {
		r.add("sha256", LevelFail, fmt.Sprintf("sha256 mismatch (manifest %s… actual %s…)", short(m.SHA256), short(sum)))
	} else {
		r.add("sha256", LevelPass, "entry sha256 matches")
	}

	// PE machine arch advisory (warn only).
	if arch, ok := peMachine(u.EntryPath); ok {
		if !archCompatible(arch) {
			r.add("arch", LevelWarn, fmt.Sprintf("entry machine type %#x may not match this host", arch))
		} else {
			r.add("arch", LevelPass, "entry architecture looks compatible")
		}
	}

	// Package root must not be empty of README (info only).
	if _, err := os.Stat(filepath.Join(u.Root, "README.md")); err != nil {
		r.add("readme", LevelWarn, "README.md missing (recommended)")
	}

	return r
}

// FileSHA256 returns lowercase hex sha256 of file.
func FileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

// peMachine reads PE machine field; ok=false if not PE.
func peMachine(path string) (uint16, bool) {
	f, err := os.Open(path)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var dos [64]byte
	if _, err := io.ReadFull(f, dos[:]); err != nil {
		return 0, false
	}
	if dos[0] != 'M' || dos[1] != 'Z' {
		return 0, false
	}
	e_lfanew := int64(uint32(dos[0x3c]) | uint32(dos[0x3d])<<8 | uint32(dos[0x3e])<<16 | uint32(dos[0x3f])<<24)
	if _, err := f.Seek(e_lfanew, io.SeekStart); err != nil {
		return 0, false
	}
	var pe [6]byte
	if _, err := io.ReadFull(f, pe[:]); err != nil {
		return 0, false
	}
	if pe[0] != 'P' || pe[1] != 'E' || pe[2] != 0 || pe[3] != 0 {
		return 0, false
	}
	var mach [2]byte
	if _, err := io.ReadFull(f, mach[:]); err != nil {
		return 0, false
	}
	return uint16(mach[0]) | uint16(mach[1])<<8, true
}

// archCompatible: AMD64 (0x8664), I386 (0x14c), ARM64 (0xaa64).
func archCompatible(m uint16) bool {
	switch m {
	case 0x8664, 0x14c, 0xaa64:
		return true
	default:
		return false
	}
}
