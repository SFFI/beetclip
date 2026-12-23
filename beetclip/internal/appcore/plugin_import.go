package appcore

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/beetclip/beetclip/internal/plugin"
	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/locales"
)

// PluginsRoot returns the directory that holds imported.json
// (parent of the search plugin dir when PluginDir ends with "search").
func (a *App) PluginsRoot() string {
	if a == nil || a.PluginDir == "" {
		return filepath.Join(UserDataDir(), "plugins")
	}
	return plugin.PluginsRootFromSearchDir(a.PluginDir)
}

// ListImportedPlugins returns imported plugin records for the settings list.
func (a *App) ListImportedPlugins() []plugin.InstalledPlugin {
	return plugin.ListImported(a.PluginsRoot())
}

// PreparePluginImport unpacks and scans a zip; caller must Install or Cleanup.
func (a *App) PreparePluginImport(zipPath string) (*plugin.ImportResult, error) {
	if a == nil {
		return nil, fmt.Errorf("app not ready")
	}
	return plugin.PrepareZip(zipPath, plugin.ImportOptions{
		PluginsRoot:  a.PluginsRoot(),
		HostProto:    search.ProtoVersion,
		ScanDefender: &plugin.DefenderScanner{}, // best-effort; may be unavailable
	})
}

// InstallPreparedPlugin installs a scanned package.
func (a *App) InstallPreparedPlugin(res *plugin.ImportResult) (*plugin.InstalledPlugin, error) {
	if a == nil {
		return nil, fmt.Errorf("app not ready")
	}
	return plugin.Install(res, plugin.ImportOptions{
		PluginsRoot: a.PluginsRoot(),
		HostProto:   search.ProtoVersion,
	})
}

// CleanupPluginImport removes temp unpack dirs after cancel/fail.
func (a *App) CleanupPluginImport(res *plugin.ImportResult) {
	plugin.CleanupTemp(res)
}

// UninstallImportedPlugin removes an imported plugin. If it is the active
// backend, falls back to local first.
func (a *App) UninstallImportedPlugin(id string) error {
	if a == nil || id == "" {
		return fmt.Errorf("invalid plugin id")
	}
	inv, err := plugin.LoadInventory(a.PluginsRoot())
	if err != nil {
		return err
	}
	if _, ok := inv.Get(id); !ok {
		return fmt.Errorf("%s", locales.PluginNotImported(id))
	}
	// Fallback if active.
	if a.ActivePlug != nil && a.ActivePlug.Get() == id {
		a.ActivateBackend("local")
	}
	if err := plugin.Uninstall(a.PluginsRoot(), id); err != nil {
		return err
	}
	a.SetStatus(locales.PluginUninstalled(id))
	return nil
}

// OpenPluginDocs opens the developer documentation when possible.
func (a *App) OpenPluginDocs() {
	candidates := []string{
		filepath.Join(exeDir(), "docs", "plugins", "README.md"),
		filepath.Join(UserDataDir(), "docs", "plugins", "README.md"),
		// Repo layout when running from source / worktree.
		filepath.Join(exeDir(), "..", "docs", "plugins", "README.md"),
		filepath.Join(exeDir(), "..", "..", "docs", "plugins", "README.md"),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			if openErr := openPath(p); openErr == nil {
				a.SetStatus(locales.PluginDocsOpened())
				return
			}
		}
	}
	a.SetStatus(locales.PluginDocsMissing())
}

func exeDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(exe)
}
