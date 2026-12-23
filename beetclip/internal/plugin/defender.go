package plugin

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// DefenderScanner invokes Microsoft Defender when available. Tests may replace
// the command runner.
type DefenderScanner struct {
	// LookPath resolves an executable; defaults to exec.LookPath.
	LookPath func(file string) (string, error)
	// Run executes the scanner; defaults to runDefenderCmd.
	Run func(ctx context.Context, bin string, args ...string) (string, error)
	// Timeout for a single scan; default 30s.
	Timeout time.Duration
}

func (d *DefenderScanner) lookPath(file string) (string, error) {
	if d != nil && d.LookPath != nil {
		return d.LookPath(file)
	}
	return exec.LookPath(file)
}

func (d *DefenderScanner) run(ctx context.Context, bin string, args ...string) (string, error) {
	if d != nil && d.Run != nil {
		return d.Run(ctx, bin, args...)
	}
	return runDefenderCmd(ctx, bin, args...)
}

func (d *DefenderScanner) timeout() time.Duration {
	if d != nil && d.Timeout > 0 {
		return d.Timeout
	}
	return 30 * time.Second
}

// ScanFile best-effort scans path via Windows Defender MpCmdRun when present.
// PowerShell file-target scan is not implemented (Start-MpScan cannot reliably
// target a single custom path across Defender versions); that branch reports
// unavailable. Never panics; returns DefenderResult.
func (d *DefenderScanner) ScanFile(path string) *DefenderResult {
	if runtime.GOOS != "windows" {
		return &DefenderResult{Status: DefenderUnavailable, Detail: "not windows"}
	}
	if path == "" {
		return &DefenderResult{Status: DefenderUnavailable, Detail: "empty path"}
	}
	if _, err := os.Stat(path); err != nil {
		return &DefenderResult{Status: DefenderError, Detail: err.Error()}
	}

	// Prefer MpCmdRun.exe from Windows Defender install.
	bin, err := d.lookPath("MpCmdRun.exe")
	if err != nil || bin == "" {
		bin = d.findMpCmdRun()
	}
	if bin == "" {
		// Fallback: PowerShell Start-MpScan (module may be absent).
		return d.scanViaPowerShell(path)
	}

	ctx, cancel := context.WithTimeout(context.Background(), d.timeout())
	defer cancel()
	// -Scan -ScanType 3 (custom) -File <path>
	out, err := d.run(ctx, bin, "-Scan", "-ScanType", "3", "-File", path)
	if err != nil {
		// MpCmdRun returns non-zero on threats sometimes; inspect output.
		if looksThreat(out) {
			return &DefenderResult{Status: DefenderThreat, Detail: trimOut(out)}
		}
		return &DefenderResult{Status: DefenderError, Detail: firstErr(err, out)}
	}
	if looksThreat(out) {
		return &DefenderResult{Status: DefenderThreat, Detail: trimOut(out)}
	}
	return &DefenderResult{Status: DefenderClean, Detail: "MpCmdRun ok"}
}

func (d *DefenderScanner) scanViaPowerShell(path string) *DefenderResult {
	ps, err := d.lookPath("powershell.exe")
	if err != nil || ps == "" {
		return &DefenderResult{Status: DefenderUnavailable, Detail: "MpCmdRun and PowerShell not found"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), d.timeout())
	defer cancel()
	script := "try { Start-MpScan -ScanType QuickScan -ErrorAction Stop; 'CLEAN' } catch { 'ERR:' + $_.Exception.Message }"
	// QuickScan does not take path on all versions; use CustomScan via -ScanType Custom not portable.
	// Prefer Defender cmdlet with PrimaryPath unavailable — mark unavailable if we cannot target file.
	// Use MpCmdRun path only for custom file; here fallback: check threat detection after no-op is weak.
	// So: attempt -ScanType Custom is not valid; return unavailable with guidance.
	_ = script
	_ = ctx
	_ = ps
	_ = path
	return &DefenderResult{Status: DefenderUnavailable, Detail: "MpCmdRun not found; PowerShell file-target scan unsupported"}
}

func (d *DefenderScanner) findMpCmdRun() string {
	candidates := []string{
		`C:\Program Files\Windows Defender\MpCmdRun.exe`,
		`C:\ProgramData\Microsoft\Windows Defender\Platform\*\MpCmdRun.exe`,
	}
	for _, c := range candidates {
		if strings.Contains(c, "*") {
			matches, _ := filepath.Glob(c)
			if len(matches) > 0 {
				return matches[len(matches)-1]
			}
			continue
		}
		if fileExists(c) {
			return c
		}
	}
	return ""
}

func runDefenderCmd(ctx context.Context, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), "BEETCLIP_SIDECAR=1")
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func looksThreat(out string) bool {
	u := strings.ToLower(out)
	// Common MpCmdRun / Defender strings
	for _, s := range []string{
		"threat",
		"found",
		"virus",
		"malware",
		"trojan",
		"behavior:",
	} {
		if strings.Contains(u, s) && !strings.Contains(u, "no threats") && !strings.Contains(u, "0 threat") {
			// "found" alone is noisy; require threat-like combo
			if s == "found" {
				continue
			}
			return true
		}
	}
	if strings.Contains(u, "threats found") && !strings.Contains(u, "no threats") && !strings.Contains(u, "0 threats") {
		return true
	}
	return false
}

func trimOut(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 400 {
		return s[:400] + "…"
	}
	return s
}

func firstErr(err error, out string) string {
	if err != nil {
		if strings.TrimSpace(out) != "" {
			return err.Error() + ": " + trimOut(out)
		}
		return err.Error()
	}
	return trimOut(out)
}

// ScanEntry runs defender against the package entry executable (best-effort).
func ScanEntry(entryPath string, d *DefenderScanner) *DefenderResult {
	if d == nil {
		d = &DefenderScanner{}
	}
	return d.ScanFile(entryPath)
}
