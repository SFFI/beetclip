package plugin

import (
	"context"
	"errors"
	"os"
	"runtime"
	"testing"
	"time"
)

func TestDefenderScanUnavailable(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("windows only")
	}
	d := &DefenderScanner{
		LookPath: func(string) (string, error) { return "", errors.New("not found") },
		Run: func(ctx context.Context, bin string, args ...string) (string, error) {
			return "", errors.New("nope")
		},
		Timeout: time.Second,
	}
	// findMpCmdRun may still find real MpCmdRun on developer machines —
	// force empty by overriding LookPath and Run; findMpCmdRun checks real paths.
	// Use non-existent path for ScanFile so we still exercise code.
	res := d.ScanFile(filepathJoin(t.TempDir(), "missing.exe"))
	if res == nil || res.Status == DefenderClean {
		t.Fatalf("want non-clean for missing file, got %+v", res)
	}
}

func TestScanEntryNilSafe(t *testing.T) {
	// nil scanner uses defaults; missing file → error/unavailable
	res := ScanEntry("", nil)
	if res == nil || res.Status == DefenderClean {
		t.Fatalf("got %+v", res)
	}
}

func TestLooksThreat(t *testing.T) {
	if !looksThreat("Threat found: Trojan") {
		t.Fatal("want threat")
	}
	if looksThreat("No threats found. Scanning finished.") {
		t.Fatal("no threat")
	}
}

// avoid importing path in signature mess
func filepathJoin(a, b string) string {
	return a + string(os.PathSeparator) + b
}
