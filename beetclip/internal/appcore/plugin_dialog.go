package appcore

import (
	"fmt"
	"strings"
	"sync"

	"github.com/beetclip/beetclip/internal/plugin"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo"
)

// importMu serializes confirm/cancel against a pending ImportResult.
var importMu sync.Mutex

// BeginPluginImport opens a file picker, scans the zip, and shows the report dialog.
// Single-flight: a second click while one import is in progress is ignored.
func (a *App) BeginPluginImport() {
	if a == nil {
		return
	}
	if !a.importInFlight.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.importInFlight.Store(false)
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: locales.ImportPlugin(),
			Filters: []mygo.FileFilter{
				{Name: "BeetClip plugin", Extensions: []string{"zip"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.ShowPluginImportReport(paths[0])
	}()
}

// ShowPluginImportReport prepares zip and opens the confirmation dialog.
func (a *App) ShowPluginImportReport(zipPath string) {
	if a == nil {
		return
	}
	res, err := a.PreparePluginImport(zipPath)
	if err != nil {
		a.updateUI(func() {
			a.ImportOpen.Set(true)
			a.ImportTitle.Set(locales.ScanReportTitle())
			a.ImportError.Set(err.Error())
			a.ImportLevel.Set(plugin.LevelFail)
			a.ImportLines.Set([]string{})
			a.ImportPending = nil
		})
		return
	}
	lines := formatScanLines(res.Report)
	level := plugin.LevelPass
	if res.Report != nil {
		level = res.Report.Level
	}
	name := zipPath
	if res.Report != nil && res.Report.Manifest != nil {
		name = res.Report.Manifest.Name + " " + res.Report.Manifest.Version
	}
	a.updateUI(func() {
		if a.ImportPending != nil && a.ImportPending != res {
			a.CleanupPluginImport(a.ImportPending)
		}
		a.ImportZipPath = zipPath
		a.ImportPending = res
		a.ImportOpen.Set(true)
		a.ImportTitle.Set(locales.ScanReportTitle() + " — " + name)
		a.ImportError.Set("")
		a.ImportLevel.Set(level)
		a.ImportLines.Set(lines)
	})
}

func formatScanLines(rep *plugin.ScanReport) []string {
	if rep == nil {
		return []string{"no report"}
	}
	out := make([]string, 0, len(rep.Checks)+2)
	for _, c := range rep.Checks {
		out = append(out, fmt.Sprintf("[%s] %s — %s", strings.ToUpper(c.Level), c.ID, c.Message))
	}
	if rep.Defender != nil {
		switch rep.Defender.Status {
		case plugin.DefenderClean:
			out = append(out, locales.DefenderClean())
		case plugin.DefenderThreat:
			out = append(out, locales.DefenderThreat())
		default:
			out = append(out, locales.DefenderUnavailable()+": "+rep.Defender.Status)
		}
	}
	return out
}

// ConfirmPluginImport installs the pending package if the scan allows it.
func (a *App) ConfirmPluginImport() {
	if a == nil {
		return
	}
	importMu.Lock()
	defer importMu.Unlock()

	if a.ImportPending == nil {
		a.ImportOpen.Set(false)
		return
	}
	pending := a.ImportPending
	rec, err := a.InstallPreparedPlugin(pending)
	if err != nil {
		a.updateUI(func() {
			a.ImportError.Set(err.Error())
			a.ImportLevel.Set(plugin.LevelFail)
		})
		return
	}
	name := ""
	if rec != nil {
		name = rec.Name
	}
	a.ImportPending = nil
	a.ImportOpen.Set(false)
	a.SetStatus(locales.PluginInstalled(name))
}

// ClosePluginImport dismisses the dialog; when cancel, cleans temp.
func (a *App) ClosePluginImport(cancel bool) {
	if a == nil {
		return
	}
	importMu.Lock()
	defer importMu.Unlock()
	if cancel && a.ImportPending != nil {
		a.CleanupPluginImport(a.ImportPending)
	}
	a.ImportPending = nil
	a.ImportOpen.Set(false)
}
