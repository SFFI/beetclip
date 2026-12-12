package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/beetclip/beetclip/internal/capture"
	"github.com/beetclip/beetclip/internal/configload"
	"github.com/beetclip/beetclip/internal/dynlang"
	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/beetclip/beetclip/internal/winutil"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	settingHotkey     = "hotkey"
	settingLimit      = "history_limit"
	settingBackend    = "search_backend"
	settingMeiliURL   = "meili_url"
	settingMeiliKey   = "meili_key"
	settingESURL      = "es_url"
	settingESKey      = "es_api_key"
	settingRedis      = "redis_addr"
	settingMemcache   = "memcached_addr"
	settingCloseAction = "close_action"
	settingOpenLogin   = "open_at_login"
	settingTab         = "ui_tab"
	settingPluginsOpen = "ui_plugins_open"
)

// Close-button actions.
const (
	closeAsk  = "ask"  // dialog: tray / quit / cancel
	closeTray = "tray" // always minimize to tray
	closeQuit = "quit" // always quit app
)

// app is the root UI state.
type app struct {
	st  *store.Store
	rt  *search.Router
	w   *capture.Watcher

	// panel / window state
	tab         *ui.Signal[int]
	query       *ui.Signal[string]
	items       *ui.Store[[]store.Item]
	favorites   *ui.Store[[]store.Item]
	status      *ui.Signal[string]
	paused      *ui.Signal[bool]
	hotkey      *ui.Signal[string]
	hotkeyKS    *ui.Signal[ui.KeyShortcut]
	backendName *ui.Signal[string]
	activePlug  *ui.Signal[string] // "local" or plugin name currently running
	limitStr    *ui.Signal[string]
	closeAction *ui.Signal[string] // ask | tray | quit
	pluginsOpen *ui.Signal[bool]   // expand other-plugin list
	openLogin   *ui.Signal[bool]   // start at login
	hkRecording *ui.Signal[bool]   // custom hotkey capture (supports Ctrl+`)

	// favorite editor
	favOpen      *ui.Signal[bool]
	favItemID    *ui.Signal[string]
	favNote      *ui.Signal[string]
	favTags      *ui.Signal[string]
	favError     *ui.Signal[string]

	// plugin settings dialog (schema comes from the sidecar)
	plugOpen    *ui.Signal[bool]
	plugTitle   *ui.Signal[string]
	plugName    *ui.Signal[string]
	plugError   *ui.Signal[string]
	plugFields  *ui.Store[[]pluginField]
	plugTesting *ui.Signal[bool]
	plugSidecar *search.Sidecar

	imagesDir string
	pluginDir string
	configDir string
	langDir   string
	// prevFocus is the window focused before BeetClip was shown (for paste).
	prevFocus uintptr
}

// langCandidates returns directories to load locale JSON from.
func (a *app) langCandidates() []string {
	exe, _ := os.Executable()
	return dynlang.DirCandidates(exe, userDataDir())
}

// pluginField is one row in the dynamic plugin settings dialog.
type pluginField struct {
	Key         string
	Label       string
	Type        string
	Placeholder string
	Secret      bool
	Value       *ui.Signal[string]
}

func userDataDir() string {
	if p, err := mygo.App.Path(mygo.PathUserData); err == nil && p != "" {
		return p
	}
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "data")
}

func newApp(st *store.Store, rt *search.Router, w *capture.Watcher, imagesDir, pluginDir string) *app {
	ctx := context.Background()
	hk, _ := st.GetSetting(ctx, settingHotkey)
	if hk == "" {
		hk = "Ctrl+Shift+V"
	}
	limit, _ := st.GetSetting(ctx, settingLimit)
	if limit == "" {
		limit = "500"
	}
	backend, _ := st.GetSetting(ctx, settingBackend)
	closeAct, _ := st.GetSetting(ctx, settingCloseAction)
	switch closeAct {
	case closeTray, closeQuit, closeAsk:
	default:
		closeAct = closeAsk
	}
	tabN := 0
	if v, _ := st.GetSetting(ctx, settingTab); v == "1" || v == "2" {
		if n, err := strconv.Atoi(v); err == nil {
			tabN = n
		}
	}
	pluginsOpen := false
	if v, _ := st.GetSetting(ctx, settingPluginsOpen); v == "1" {
		pluginsOpen = true
	}
	// Prefer stored preference; sync from OS when the app is ready (avoid
	// blocking in unit tests where the main loop is not running).
	openLogin := false
	if v, _ := st.GetSetting(ctx, settingOpenLogin); v == "1" {
		openLogin = true
	}

	var ks ui.KeyShortcut
	if parsed, err := ui.ParseKeyShortcut(hk); err == nil {
		ks = parsed
	}

	cfgDir := filepath.Join(userDataDir(), "plugin-config")
	_ = os.MkdirAll(cfgDir, 0o755)

	return &app{
		st:           st,
		rt:           rt,
		w:            w,
		tab:          ui.NewSignal(tabN),
		query:        ui.NewSignal(""),
		items:        ui.NewStore([]store.Item{}),
		favorites:    ui.NewStore([]store.Item{}),
		status:       ui.NewSignal(locales.Ready()),
		paused:       ui.NewSignal(false),
		hotkey:       ui.NewSignal(hk),
		hotkeyKS:     ui.NewSignal(ks),
		backendName:  ui.NewSignal(backend),
		activePlug:   ui.NewSignal(firstNonEmpty(backend, "local")),
		limitStr:     ui.NewSignal(limit),
		closeAction:  ui.NewSignal(closeAct),
		pluginsOpen:  ui.NewSignal(pluginsOpen),
		openLogin:    ui.NewSignal(openLogin),
		hkRecording:  ui.NewSignal(false),
		favOpen:      ui.NewSignal(false),
		favItemID:    ui.NewSignal(""),
		favNote:      ui.NewSignal(""),
		favTags:      ui.NewSignal(""),
		favError:     ui.NewSignal(""),
		plugOpen:     ui.NewSignal(false),
		plugTitle:    ui.NewSignal(""),
		plugName:     ui.NewSignal(""),
		plugError:    ui.NewSignal(""),
		plugFields:   ui.NewStore([]pluginField{}),
		plugTesting:  ui.NewSignal(false),
		imagesDir:    imagesDir,
		pluginDir:    pluginDir,
		configDir:    cfgDir,
	}
}

func (a *app) refresh() {
	ctx := context.Background()
	q := a.query.Get()
	limit := 300

	// Prefer SearchRouter so external full-text backends actually serve queries.
	var list []store.Item
	var err error
	if search.NormalizeQuery(q) != "" && a.rt != nil {
		res, serr := a.rt.Search(ctx, q, limit)
		if serr == nil {
			ids := make([]string, 0, len(res.Hits))
			for _, h := range res.Hits {
				ids = append(ids, h.ID)
			}
			list, err = a.st.ListByIDs(ctx, ids)
			if res.Degraded {
				a.backendName.Set(res.Backend)
			} else {
				a.backendName.Set(res.Backend)
			}
		} else {
			list, err = a.st.List(ctx, q, false, limit)
		}
	} else {
		list, err = a.st.List(ctx, q, false, limit)
	}
	if err != nil {
		a.status.Set(locales.LoadFailed(err.Error()))
		return
	}
	a.items.Set(list)
	favs, err := a.st.List(ctx, q, true, limit)
	if err == nil {
		a.favorites.Set(favs)
	}
	if a.rt != nil {
		a.backendName.Set(a.rt.ActiveName())
	}
}

func (a *app) setStatus(msg string) {
	a.status.Set(msg)
}

// copyToClipboard writes item payload and marks self-write.
func (a *app) copyToClipboard(it store.Item) bool {
	a.w.MarkSelfWrite()
	if it.Kind == store.KindImage && it.ImagePath != "" {
		data, err := os.ReadFile(it.ImagePath)
		if err == nil {
			if err := mygo.Clipboard.WriteImage(data); err == nil {
				a.setStatus(locales.CopiedImage())
				return true
			}
		}
		a.setStatus(locales.ReadImageFailed())
		return false
	}
	mygo.Clipboard.WriteText(it.ContentText)
	a.setStatus(locales.Copied())
	return true
}

// onItemClick copies the item; if the previous focus was a text input,
// pastes into it and minimizes BeetClip to the tray.
func (a *app) onItemClick(it store.Item) {
	if !a.copyToClipboard(it) {
		return
	}
	prev := a.prevFocus
	if prev == 0 {
		prev = winutil.Foreground()
	}
	if winutil.IsEditFocused(prev) {
		// Brief delay so clipboard write settles before Ctrl+V.
		go func(hwnd uintptr) {
			time.Sleep(80 * time.Millisecond)
			if winutil.PasteInto(hwnd) {
				if mainWin != nil {
					mainWin.Hide()
				}
				if a != nil {
					a.setStatus(locales.MinimizedToTray())
				}
			}
		}(prev)
	}
}

func (a *app) openFavorite(it store.Item) {
	a.favItemID.Set(it.ID)
	a.favNote.Set(it.Note)
	tags := strings.Join(it.Tags, ", ")
	a.favTags.Set(tags)
	a.favError.Set("")
	a.favOpen.Set(true)
}

func (a *app) saveFavorite() {
	id := a.favItemID.Get()
	note := strings.TrimSpace(a.favNote.Get())
	if note == "" {
		a.favError.Set(locales.NoteRequired())
		return
	}
	var tags []string
	for _, t := range strings.Split(a.favTags.Get(), ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			tags = append(tags, t)
		}
	}
	ctx := context.Background()
	if err := a.st.AddFavorite(ctx, id, note, tags); err != nil {
		a.favError.Set(err.Error())
		return
	}
	// index update
	if docs, err := a.st.ItemDocs(ctx, []string{id}); err == nil && len(docs) > 0 {
		_ = a.rt.Index(ctx, toDocs(docs))
	}
	a.favOpen.Set(false)
	a.setStatus(locales.Favorited())
	a.refresh()
}

func (a *app) unfavorite(id string) {
	ctx := context.Background()
	_ = a.st.RemoveFavorite(ctx, id)
	if docs, err := a.st.ItemDocs(ctx, []string{id}); err == nil && len(docs) > 0 {
		_ = a.rt.Index(ctx, toDocs(docs))
	}
	a.setStatus(locales.Unfavorited())
	a.refresh()
}

func (a *app) deleteItem(id string) {
	ctx := context.Background()
	_ = a.st.DeleteItem(ctx, id)
	_ = a.rt.Delete(ctx, []string{id})
	a.setStatus(locales.Deleted())
	a.refresh()
}

func (a *app) clearNonFav() {
	ctx := context.Background()
	n, _ := a.st.ClearNonFavorites(ctx)
	a.setStatus(locales.ClearedNonFav(int(n)))
	a.refresh()
}

func (a *app) applySettings() {
	ctx := context.Background()
	_ = a.st.SetSetting(ctx, settingHotkey, strings.TrimSpace(a.hotkey.Get()))
	if n, err := strconv.Atoi(strings.TrimSpace(a.limitStr.Get())); err == nil && n > 0 {
		a.st.SetLimit(n)
		_ = a.st.SetSetting(ctx, settingLimit, strconv.Itoa(n))
	}
	backend := strings.TrimSpace(a.backendName.Get())
	_ = a.st.SetSetting(ctx, settingBackend, backend)
	ca := strings.TrimSpace(a.closeAction.Get())
	if ca != closeAsk && ca != closeTray && ca != closeQuit {
		ca = closeAsk
	}
	_ = a.st.SetSetting(ctx, settingCloseAction, ca)
	// UI selections restored on next launch.
	_ = a.st.SetSetting(ctx, settingTab, strconv.Itoa(a.tab.Get()))
	if a.pluginsOpen.Get() {
		_ = a.st.SetSetting(ctx, settingPluginsOpen, "1")
	} else {
		_ = a.st.SetSetting(ctx, settingPluginsOpen, "0")
	}
	// Login item
	wantLogin := a.openLogin.Get()
	_ = a.st.SetSetting(ctx, settingOpenLogin, boolSetting(wantLogin))
	if err := mygo.App.SetOpenAtLogin(wantLogin); err != nil {
		log.Println("SetOpenAtLogin:", err)
		a.setStatus("开机自启设置失败: " + err.Error())
		// resync switch with system reality
		a.openLogin.Set(mygo.App.OpenAtLogin())
		_ = a.st.SetSetting(ctx, settingOpenLogin, boolSetting(mygo.App.OpenAtLogin()))
	}

	a.setStatus(locales.SettingsSaved())
	a.registerHotkey()
	a.activateBackend(backend)
}

func boolSetting(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// applyConfigYAML loads config.yaml (exe dir or user data) and fills settings
// that are not yet stored. Values already saved from the UI win, so a shipped
// template like close_action: ask cannot overwrite the user's "tray" choice.
func applyConfigYAML(st *store.Store) {
	exe, _ := os.Executable()
	f, path, err := configload.Load(configload.Paths(exe, userDataDir()))
	if err != nil {
		log.Println("config.yaml:", err)
		return
	}
	if f == nil {
		return
	}
	log.Printf("config.yaml: loaded %s", path)
	ctx := context.Background()

	setIfEmpty := func(key, val string) {
		if strings.TrimSpace(val) == "" {
			return
		}
		if cur, err := st.GetSetting(ctx, key); err == nil && strings.TrimSpace(cur) != "" {
			return // UI / previous run already saved this
		}
		_ = st.SetSetting(ctx, key, val)
	}

	if f.CloseAction != "" {
		setIfEmpty(settingCloseAction, configload.NormalizeCloseAction(f.CloseAction))
	}
	if f.OpenAtLogin != nil {
		setIfEmpty(settingOpenLogin, boolSetting(*f.OpenAtLogin))
	}
	setIfEmpty(settingHotkey, strings.TrimSpace(f.Hotkey))
	if f.HistoryLimit > 0 {
		setIfEmpty(settingLimit, strconv.Itoa(f.HistoryLimit))
	}
	setIfEmpty(settingBackend, strings.TrimSpace(f.SearchBackend))
}

// sidecarEnv only points plugins at the shared config directory; each plugin
// owns its own settings file under that directory.
func (a *app) sidecarEnv(name string) map[string]string {
	return map[string]string{"BEETCLIP_CONFIG_DIR": a.configDir}
}

// ensureSidecar returns the running sidecar for name, or starts one.
// When name is the active backend, the existing process is reused (not closed by settings UI).
func (a *app) ensureSidecar(name string) (*search.Sidecar, error) {
	if name == "" || name == "local" {
		return nil, fmt.Errorf("%s", locales.LocalNoPluginSettings())
	}
	// Reuse already-running active sidecar to avoid duplicate processes.
	if b := a.rt.ActiveBackend(); b != nil {
		if sc, ok := b.(*search.Sidecar); ok && sc.Name() == name {
			return sc, nil
		}
	}
	path := findPluginBinary(a.pluginDir, name)
	if path == "" {
		return nil, fmt.Errorf("%s", locales.PluginNotFound(name))
	}
	return search.StartSidecar(context.Background(), name, path, a.sidecarEnv(name))
}

// isPluginRunning reports whether a sidecar for name is the active backend.
func (a *app) isPluginRunning(name string) bool {
	if name == "" || name == "local" {
		return a.activePlug.Get() == "local"
	}
	return a.rt.IsActive(name) && a.activePlug.Get() == name
}

// openPluginSettings loads schema+values from the plugin and shows its dialog.
func (a *app) openPluginSettings(name string) {
	if name == "" || name == "local" {
		a.setStatus(locales.LocalNoPluginSettings())
		return
	}
	a.plugName.Set(name)
	a.plugTitle.Set(locales.PluginSettingsTitle(name))
	a.plugError.Set("")
	a.plugFields.Set(nil)
	a.plugOpen.Set(true)

	go func() {
		sc, err := a.ensureSidecar(name)
		if err != nil {
			win := mainWin
			if win != nil {
				win.Update(func() {
					a.plugError.Set(err.Error())
				})
			}
			return
		}
		// Keep temporary sidecar until dialog closes — store on app for save.
		ctx := context.Background()
		schema, err := sc.SettingsSchemaRPC(ctx)
		if err != nil {
			_ = sc.Close()
			if win := mainWin; win != nil {
				win.Update(func() { a.plugError.Set(err.Error()) })
			}
			return
		}
		values, _ := sc.GetSettingsRPC(ctx)
		fields := make([]pluginField, 0, len(schema.Fields))
		for _, f := range schema.Fields {
			val := values[f.Key]
			if val == "" {
				val = f.Default
			}
			fields = append(fields, pluginField{
				Key:         f.Key,
				Label:       f.Label,
				Type:        f.Type,
				Placeholder: f.Placeholder,
				Secret:      f.Secret || f.Type == "password",
				Value:       ui.NewSignal(val),
			})
		}
		title := schema.Title
		if title == "" {
			title = name + " 设置"
		}
		if win := mainWin; win != nil {
			win.Update(func() {
				a.plugTitle.Set(title)
				a.plugFields.Set(fields)
				a.plugSidecar = sc // kept until save/close
			})
		} else {
			_ = sc.Close()
		}
	}()
}

func (a *app) savePluginSettings() {
	name := a.plugName.Get()
	sc := a.plugSidecar
	if sc == nil {
		// restart and save via new process
		go func() {
			tmp, err := a.ensureSidecar(name)
			if err != nil {
				if win := mainWin; win != nil {
					win.Update(func() { a.plugError.Set(err.Error()) })
				}
				return
			}
			a.doSavePluginSettings(tmp, name)
			_ = tmp.Close()
		}()
		return
	}
	go a.doSavePluginSettings(sc, name)
}

func (a *app) doSavePluginSettings(sc *search.Sidecar, name string) {
	values := map[string]string{}
	for _, f := range a.plugFields.Peek() {
		if f.Value != nil {
			values[f.Key] = f.Value.Get()
		}
	}
	ctx := context.Background()
	if err := sc.SetSettingsRPC(ctx, values); err != nil {
		if win := mainWin; win != nil {
			win.Update(func() { a.plugError.Set(err.Error()) })
		}
		return
	}
	// If this backend is active, restart so new settings load.
	active := a.backendName.Get()
	if win := mainWin; win != nil {
		win.Update(func() {
			a.plugOpen.Set(false)
			a.setStatus(locales.PluginSettingsSaved(name))
			if a.plugSidecar != nil && a.plugSidecar != sc {
				_ = a.plugSidecar.Close()
			}
			a.plugSidecar = nil
		})
	}
	if active == name {
		a.activateBackend(name)
	}
}

func (a *app) closePluginSettings() {
	if a.plugSidecar != nil {
		// Never kill the active backend's process when closing the dialog.
		active := a.rt.ActiveBackend()
		if active == nil || a.plugSidecar != active {
			_ = a.plugSidecar.Close()
		}
		a.plugSidecar = nil
	}
	a.plugOpen.Set(false)
}

// activateBackend restarts sidecar for chosen backend name.
// Skips restart when that plugin is already running (unless force).
func (a *app) activateBackend(name string) {
	a.activateBackendForce(name, false)
}

func (a *app) activateBackendForce(name string, force bool) {
	ctx := context.Background()
	name = strings.TrimSpace(name)
	if name == "" {
		name = "local"
	}

	// Already running this backend — do not spawn a duplicate.
	if !force && a.isPluginRunning(name) {
		h := a.rt.Health(ctx)
		if name == "local" || h.OK {
			a.backendName.Set(name)
			a.activePlug.Set(name)
			_ = a.st.SetSetting(ctx, settingBackend, name)
			if name == "local" {
				a.setStatus(locales.LocalAlreadyRunning())
			} else {
				a.setStatus(locales.AlreadyRunning(name))
			}
			return
		}
		// unhealthy → fall through and restart
	}

	a.backendName.Set(name)
	a.activePlug.Set(name)
	_ = a.st.SetSetting(ctx, settingBackend, name)

	// close existing external sidecar
	_ = a.rt.Close()
	a.rt.SetActive(nil)

	if name == "local" {
		a.setStatus(locales.UsingLocal())
		return
	}
	path := findPluginBinary(a.pluginDir, name)
	if path == "" {
		a.setStatus(locales.PluginMissingFallback(name))
		a.activePlug.Set("local")
		return
	}
	sc, err := search.StartSidecar(ctx, name, path, a.sidecarEnv(name))
	if err != nil {
		a.setStatus(locales.StartFailed(err.Error()))
		a.rt.SetActive(nil)
		a.activePlug.Set("local")
		return
	}
	a.rt.SetActive(sc)
	a.activePlug.Set(name)
	// reindex all
	if ids, err := a.st.AllIDs(ctx); err == nil {
		if docs, err := a.st.ItemDocs(ctx, ids); err == nil {
			_ = a.rt.Index(ctx, toDocs(docs))
		}
	}
	a.setStatus(locales.StartedBackend(name))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func findPluginBinary(dir, name string) string {
	candidates := []string{
		filepath.Join(dir, name+".exe"),
		filepath.Join(dir, name),
		filepath.Join(dir, "plugins", "bin", name+".exe"),
		filepath.Join(dir, "plugins", "bin", name),
		filepath.Join(dir, "plugins", "search", name+".exe"),
		filepath.Join(dir, "plugins", "search", name),
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c
		}
	}
	return ""
}

func toDocs(m []map[string]any) []search.Doc {
	out := make([]search.Doc, 0, len(m))
	for _, row := range m {
		d := search.Doc{
			ID:         asStr(row["id"]),
			Kind:       asStr(row["kind"]),
			Text:       asStr(row["text"]),
			Note:       asStr(row["note"]),
			CreatedAt:  asInt(row["created_at"]),
			IsFavorite: asBool(row["is_favorite"]),
		}
		if tags, ok := row["tags"].([]string); ok {
			d.Tags = tags
		} else if raw, ok := row["tags"]; ok && raw != nil {
			b, _ := json.Marshal(raw)
			_ = json.Unmarshal(b, &d.Tags)
		}
		out = append(out, d)
	}
	return out
}

func asStr(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func asInt(v any) int64 {
	switch t := v.(type) {
	case int64:
		return t
	case float64:
		return int64(t)
	case int:
		return int64(t)
	default:
		return 0
	}
}

func asBool(v any) bool {
	b, _ := v.(bool)
	return b
}

// registeredHotkey tracks the accelerator currently installed with the OS.
var registeredHotkey string

// applyHotkeyFromRecorder installs the shortcut currently held in hotkeyKS.
func (a *app) applyHotkeyFromRecorder() {
	ks := a.hotkeyKS.Get()
	ctx := context.Background()
	if ks.IsZero() {
		a.hotkey.Set("")
		if registeredHotkey != "" {
			mygo.GlobalShortcut.Unregister(registeredHotkey)
			registeredHotkey = ""
		}
		_ = a.st.SetSetting(ctx, settingHotkey, "")
		a.setStatus(locales.HotkeyCleared())
		return
	}
	// Accelerator() is the form mygo.GlobalShortcut.Register accepts.
	acc := ks.Accelerator()
	a.hotkey.Set(acc)
	_ = a.st.SetSetting(ctx, settingHotkey, acc)
	a.registerHotkey()
}

// formatAccelerator builds a GlobalShortcut accelerator string, including keys
// MyGo's keyName omits (e.g. backquote / Ctrl+`).
func formatAccelerator(mods ui.Modifiers, key ui.Key) string {
	if ks := (ui.KeyShortcut{Mods: mods, Key: key}); ks.Accelerator() != "" {
		return ks.Accelerator()
	}
	var parts []string
	if mods&ui.Super != 0 {
		parts = append(parts, "Super")
	}
	if mods&ui.Ctrl != 0 {
		parts = append(parts, "Ctrl")
	}
	if mods&ui.Alt != 0 {
		parts = append(parts, "Alt")
	}
	if mods&ui.Shift != 0 {
		parts = append(parts, "Shift")
	}
	if len(parts) == 0 {
		return ""
	}
	var keyPart string
	switch key {
	case ui.KeyBackquote:
		keyPart = "`"
	case ui.KeyBracketLeft:
		keyPart = "["
	case ui.KeyBracketRight:
		keyPart = "]"
	case ui.KeyBackslash:
		keyPart = "\\"
	case ui.KeySemicolon:
		keyPart = ";"
	case ui.KeyQuote:
		keyPart = "'"
	default:
		return ""
	}
	return strings.Join(append(parts, keyPart), "+")
}

// captureHotkey handles keys while recording a new global shortcut.
func (a *app) captureHotkey(e ui.KeyEvent) bool {
	if !a.hkRecording.Get() {
		return false
	}
	if e.Key == ui.KeyUnknown {
		return true // modifier only
	}
	if e.Key == ui.KeyEscape {
		a.hkRecording.Set(false)
		a.setStatus(locales.HotkeyUnset())
		return true
	}
	// Need Ctrl/Alt/Super, or a function key (no shift-only).
	hasMod := e.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
	isF := e.Key >= ui.KeyF1 && e.Key <= ui.KeyF12
	if !hasMod && !isF {
		return true
	}
	acc := formatAccelerator(e.Mods, e.Key)
	if acc == "" {
		return true
	}
	a.hkRecording.Set(false)
	a.hotkey.Set(acc)
	_ = a.st.SetSetting(context.Background(), settingHotkey, acc)
	a.registerHotkey()
	return true
}

func (a *app) registerHotkey() {
	hk := strings.TrimSpace(a.hotkey.Get())
	if registeredHotkey != "" {
		mygo.GlobalShortcut.Unregister(registeredHotkey)
		registeredHotkey = ""
	}
	if hk == "" {
		a.setStatus(locales.HotkeyUnset())
		return
	}
	// Prefer accelerator form from ParseKeyShortcut when possible.
	candidates := []string{hk}
	if ks, err := ui.ParseKeyShortcut(hk); err == nil && !ks.IsZero() {
		candidates = append([]string{ks.Accelerator()}, candidates...)
	}
	var lastErr error
	for _, acc := range candidates {
		err := mygo.GlobalShortcut.Register(acc, func() {
			showMain()
		})
		if err == nil {
			registeredHotkey = acc
			a.hotkey.Set(acc)
			a.setStatus(locales.HotkeyActive(acc))
			return
		}
		lastErr = err
		mygo.GlobalShortcut.Unregister(acc)
	}
	msg := locales.HotkeyRegisterFailed()
	if lastErr != nil {
		msg = locales.HotkeyRegisterFailedWith(lastErr.Error())
	}
	a.setStatus(msg)
	log.Println("hotkey:", lastErr)
}

// --- views ---

var (
	pageStyle = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(16), s.Gap(10))
	muted     = s.TextColor(s.Palette.TextMuted)
	titleSt   = s.Of(s.FontSize(20), s.FontWeight(s.Bold))
	rowSt     = s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(8), s.Align(s.Center))
	cardSt    = s.Of(s.Width(s.Fill), s.Padding(10), s.Gap(6), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(s.Palette.Surface))
)

func (a *app) view() {
	// Fixed chrome on top; tab body is a single shrinking region so
	// ScrollViews are clipped to the window and can scroll to the last row.
	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text("BeetClip").Style(titleSt)
			ui.Text(a.status).Style(muted)
		})

		ui.Segmented(a.tab, locales.TabHistory(), locales.TabFavorites(), locales.TabSettings())

		// Remaining height only — must shrink, not expand to content.
		ui.Column().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.MinHeight(0),
			s.Shrink(1),
			s.Grow(1),
			s.Gap(0),
		).Children(func() {
			ui.Show(func() bool { return a.tab.Get() == 0 }, func() { a.historyView() })
			ui.Show(func() bool { return a.tab.Get() == 1 }, func() { a.favoritesView() })
			ui.Show(func() bool { return a.tab.Get() == 2 }, func() { a.settingsView() })
		})
	})

	// Favorite dialog
	ui.Dialog(a.favOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(360), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text(locales.FavoriteTitle()).Style(s.FontWeight(s.Bold))
			ui.Text(locales.NoteRequiredLabel()).Style(muted)
			ui.TextInput(a.favNote).Placeholder(locales.NotePlaceholder())
			ui.Text(locales.TagsLabel()).Style(muted)
			ui.TextInput(a.favTags).Placeholder(locales.TagsPlaceholder())
			ui.Text(a.favError).Style(s.TextColor(s.Palette.Danger))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.Cancel()).OnClick(func() { a.favOpen.Set(false) })
				ui.PrimaryButton(locales.SaveFavorite()).OnClick(func() { a.saveFavorite() })
			})
		})
	})

	// Plugin settings dialog — fields declared by the plugin via RPC.
	ui.Dialog(a.plugOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(420), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text(a.plugTitle).Style(s.FontWeight(s.Bold))
			ui.Text(a.plugError).Style(s.TextColor(s.Palette.Danger))
			ui.Dynamic(func() {
				fields := a.plugFields.Get()
				if len(fields) == 0 {
					ui.Text(locales.LoadingPluginSettings()).Style(muted)
					return
				}
				for _, f := range fields {
					f := f
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Text(f.Label).Style(s.Width(140))
						if f.Secret {
							ui.TextInput(f.Value).Placeholder(f.Placeholder).Password(true).Style(s.Width(s.Fill))
						} else {
							ui.TextInput(f.Value).Placeholder(f.Placeholder).Style(s.Width(s.Fill))
						}
					})
				}
			})
			ui.Text(locales.PluginConfigHint()).Style(muted)
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.Cancel()).OnClick(func() { a.closePluginSettings() })
				ui.PrimaryButton(locales.Save()).OnClick(func() { a.savePluginSettings() })
			})
		})
	})
}

func (a *app) historyView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(a.query).Placeholder(locales.SearchHistory()).Style(s.Width(s.Fill)).OnChange(func() { a.refresh() })
			ui.Button(locales.Refresh()).OnClick(func() { a.refresh() })
			ui.Button(locales.ClearNonFav()).OnClick(func() { a.clearNonFav() })
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Dynamic(func() {
				list := a.items.Get()
				if len(list) == 0 {
					ui.Text(locales.EmptyHistory()).Style(muted)
					return
				}
				for _, it := range list {
					a.itemRow(it, false)
				}
			})
		})
	})
}

func (a *app) favoritesView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.Text(locales.FavoritesHint()).Style(muted)
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Shrink(1)).Children(func() {
			ui.Dynamic(func() {
				list := a.favorites.Get()
				if len(list) == 0 {
					ui.Text(locales.EmptyFavorites()).Style(muted)
					return
				}
				for _, it := range list {
					a.itemRow(it, true)
				}
			})
		})
	})
}

// --- SVG icon buttons (top-right of each history card) ---

var (
	iconCopy = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="13" height="13" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>`))
	iconStar = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="currentColor" stroke="currentColor" stroke-width="1"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`))
	iconStarOutline = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/></svg>`))
	iconTrash = ui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><polyline points="3 6 5 6 21 6"/><path d="M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2"/></svg>`))
)

func (a *app) itemRow(it store.Item, showNote bool) {
	// Whole card is clickable → copy (+ paste-to-input / tray when applicable).
	ui.Column().Style(cardSt).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			// No text/image type badge — only timestamp.
			ui.Text(it.LastSeenAt.Format("2006-01-02 15:04")).Style(muted)
			ui.Row().Style(s.Gap(2)).Children(func() {
				// Copy
				ui.ButtonBase().Style(s.Padding(4), s.Radius(6)).
					Children(func() {
						ui.Icon(iconCopy).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
					}).
					OnClick(func() { a.copyToClipboard(it) })
				// Favorite: outline → filled green; click toggles
				favSVG := iconStarOutline
				favColor := s.Palette.TextMuted
				if it.IsFavorite {
					favSVG = iconStar
					favColor = s.Palette.Success
				}
				ui.ButtonBase().Style(s.Padding(4), s.Radius(6)).
					Children(func() {
						ui.Icon(favSVG).Style(s.FontSize(15), s.TextColor(favColor))
					}).
					OnClick(func() {
						if it.IsFavorite {
							a.unfavorite(it.ID)
						} else {
							a.openFavorite(it)
						}
					})
				// Delete
				ui.ButtonBase().Style(s.Padding(4), s.Radius(6)).
					Children(func() {
						ui.Icon(iconTrash).Style(s.FontSize(15), s.TextColor(s.Palette.TextMuted))
					}).
					OnClick(func() { a.deleteItem(it.ID) })
			})
		})

		// Clickable body
		ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(4, 0)).
			OnClick(func() { a.onItemClick(it) }).
			Children(func() {
				if it.Kind == store.KindImage && it.ThumbPath != "" {
					if bm, err := ui.DecodeBitmapScaled(mustRead(it.ThumbPath), 128); err == nil && bm != nil {
						ui.Image(bm).Style(s.Width(96), s.Height(96))
					} else {
						ui.Text(locales.ImagePlaceholder()).Style(muted)
					}
				} else {
					ui.Text(it.Preview(200)).Style(s.Width(s.Fill))
				}
				if showNote && it.Note != "" {
					ui.Text(locales.NotePrefix()+it.Note).Style(muted)
					if len(it.Tags) > 0 {
						ui.Text(locales.TagsPrefix()+strings.Join(it.Tags, ", ")).Style(muted)
					}
				}
			})
	})
}

func (a *app) settingsView() {
	// ScrollView must be the only height-constrained scroller; padding lives on
	// the inner column so the last row can scroll fully into view.
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(0)).Children(func() {
		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.MinHeight(0),
			s.Shrink(1),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Gap(14),
				// Extra bottom room so the action buttons clear the scroll edge.
				s.PaddingTop(4),
				s.PaddingBottom(48),
				s.PaddingLeft(16),
				s.PaddingRight(16),
			).Children(func() {
				ui.Text(locales.General()).Style(s.FontWeight(s.Bold))

				// Language switcher — buttons from catalogs on disk / built-in.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.Language()).Style(muted)
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Dynamic(func() {
							tags := a.languageTags()
							for _, tag := range tags {
								tag := tag
								label := languageLabel(tag)
								ui.Button(label).Style(s.MinWidth(110)).OnClick(func() {
									mygo.App.SetLocale(tag)
									a.setStatus(locales.Language() + ": " + label)
								})
							}
						})
						ui.Button(locales.ReloadLanguages()).Style(s.MinWidth(160)).OnClick(func() {
							a.reloadLanguages()
						})
					})
				})

				// Custom capture so Ctrl+` works (MyGo ShortcutRecorder rejects
				// KeyBackquote). Label must be a func() string — not func()().
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.GlobalHotkey()).Style(muted)
					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.ButtonBase().
							Label(func() string {
								if a.hkRecording.Get() {
									return locales.HotkeyRecording()
								}
								hk := a.hotkey.Get()
								if hk == "" {
									return locales.ClickToRecord()
								}
								return hk
							}).
							Style(
								s.Width(s.Fill),
								s.MinWidth(200),
								s.Padding(10, 12),
								s.Radius(6),
								s.BorderWidth(1),
								s.BorderColor(s.Palette.Border),
								s.Background(s.Palette.Surface),
								s.TextAlign(s.Start),
							).
							OnClick(func() {
								a.hkRecording.Set(true)
								if registeredHotkey != "" {
									mygo.GlobalShortcut.Unregister(registeredHotkey)
									registeredHotkey = ""
								}
								a.setStatus(locales.HotkeyRecording())
							}).
							OnKey(func(e ui.KeyEvent) bool {
								return a.captureHotkey(e)
							})
					})
				})

				// Login item — save immediately when the switch changes.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.OpenAtLogin()).Style(muted)
					loginInit := false
					ui.Watch(func() bool { return a.openLogin.Get() }, func(v, prev bool) {
						if !loginInit {
							loginInit = true
							return
						}
						if v == prev {
							return
						}
						ctx := context.Background()
						_ = a.st.SetSetting(ctx, settingOpenLogin, boolSetting(v))
						if err := mygo.App.SetOpenAtLogin(v); err != nil {
							log.Println("SetOpenAtLogin:", err)
							a.setStatus("开机自启设置失败: " + err.Error())
							a.openLogin.Set(mygo.App.OpenAtLogin())
							_ = a.st.SetSetting(ctx, settingOpenLogin, boolSetting(mygo.App.OpenAtLogin()))
							return
						}
						a.setStatus(locales.SettingsSaved())
					})
					ui.Switch(a.openLogin, locales.OpenAtLogin())
				})

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.HistoryLimit()).Style(muted)
					ui.TextInput(a.limitStr).Style(s.Width(160), s.MaxWidth(s.Fill))
				})

				// Close-button behavior: ask | tray | quit
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.CloseAction()).Style(muted)
					ui.Dynamic(func() {
						cur := a.closeAction.Get()
						opt := func(label, mode string) {
							isOn := cur == mode
							btn := ui.Button(label).Style(s.MinWidth(120))
							if isOn {
								btn = btn.Style(s.MinWidth(120), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
							}
							btn.OnClick(func() {
								a.closeAction.Set(mode)
								// Persist immediately (not only on 保存通用设置).
								_ = a.st.SetSetting(context.Background(), settingCloseAction, mode)
								a.setStatus(locales.SettingsSaved())
							})
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							opt(locales.CloseAsk(), closeAsk)
							opt(locales.CloseTray(), closeTray)
							opt(locales.CloseQuit(), closeQuit)
						})
					})
				})

				ui.Text(locales.SearchBackend()).Style(s.FontWeight(s.Bold))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(locales.Current()).Style(s.Width(80))
					ui.Text(a.backendName).Style(s.Width(s.Fill), s.MaxWidth(s.Fill))
				})
				ui.Text(locales.PluginConnHint()).Style(muted)

				pluginRow := func(label, name string) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
						ui.Text(label).Style(s.Width(120), s.MaxWidth(s.Fill))
						ui.Dynamic(func() {
							running := a.activePlug.Get() == name
							if running {
								ui.Badge(locales.Running()).Style(s.TextColor(s.Palette.Success))
								if name == "local" {
									ui.Button(locales.InUse()).Disabled(true).Style(s.Width(72))
								} else {
									ui.Button(locales.Restart()).Style(s.Width(72)).OnClick(func() {
										a.activateBackendForce(name, true)
									})
								}
							} else {
								ui.Button(locales.Enable()).Style(s.Width(72)).OnClick(func() {
									a.activateBackend(name)
									if a.pluginsOpen != nil {
										a.pluginsOpen.Set(false)
									}
								})
							}
							ui.Button(locales.SettingsAction()).Style(s.Width(88)).OnClick(func() { a.openPluginSettings(name) })
						})
					})
				}

				// Only the active backend is always visible; the rest hide
				// behind a collapsible until the user wants to switch.
				ui.Dynamic(func() {
					cur := a.activePlug.Get()
					if cur == "" {
						cur = "local"
					}
					pluginRow(pluginLabelFor(cur), cur)
				})
				ui.Collapsible(locales.OtherPlugins(), a.pluginsOpen, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						pluginRow(locales.LocalFTS(), "local")
						pluginRow("Meilisearch", "meilisearch")
						pluginRow("Elasticsearch", "elasticsearch")
						pluginRow(locales.RedisCache(), "redis")
						pluginRow("Memcached", "memcached")
						pluginRow(locales.MockTest(), "mock")
					})
				})

				ui.Text(locales.NotesSection()).Style(s.FontWeight(s.Bold))
				ui.Text(locales.HintPluginSettings()).Style(muted)
				ui.Text(locales.HintFullText()).Style(muted)
				ui.Text(locales.HintCache()).Style(muted)
				ui.Text(locales.HintAI()).Style(muted)

					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.PrimaryButton(locales.SaveGeneral()).OnClick(func() { a.applySettings() })
						ui.Button(locales.TestConnection()).OnClick(func() {
							a.activateBackend(strings.TrimSpace(a.backendName.Get()))
							h := a.rt.Health(context.Background())
							if h.OK {
								a.setStatus(locales.ConnOk(a.backendName.Get()))
							} else {
								a.setStatus(locales.ConnFail(h.Detail))
							}
						})
						ui.Button(locales.CheckUpdates()).OnClick(func() {
							updater.CheckForUpdates()
						})
					})
			})
		})
	})
}

func pluginLabelFor(name string) string {
	switch name {
	case "local":
		return locales.LocalFTS()
	case "meilisearch":
		return "Meilisearch"
	case "elasticsearch":
		return "Elasticsearch"
	case "redis":
		return locales.RedisCache()
	case "memcached":
		return "Memcached"
	case "mock":
		return locales.MockTest()
	default:
		return name
	}
}

// languageTags lists locales available at runtime (disk override + built-ins).
func (a *app) languageTags() []string {
	seen := map[string]bool{}
	var tags []string
	add := func(t string) {
		if t == "" || seen[t] {
			return
		}
		seen[t] = true
		tags = append(tags, t)
	}
	for _, t := range mygo.App.Languages() {
		add(t)
	}
	if a.langDir != "" {
		if disk, err := dynlang.Tags(a.langDir); err == nil {
			for _, t := range disk {
				add(t)
			}
		}
	}
	// Always offer the two shipped languages even if App.Languages is empty.
	add("zh-Hans")
	add("en")
	return tags
}

func languageLabel(tag string) string {
	if n := i18n.Autonym(tag); n != "" {
		return n
	}
	return tag
}

func (a *app) reloadLanguages() {
	cat, dir, err := dynlang.Load(a.langCandidates(), "zh-Hans")
	if err != nil || cat == nil {
		a.setStatus(locales.LangReloaded() + " (embedded)")
		return
	}
	locales.Catalog = cat
	i18n.Register(cat)
	if dir != "" {
		a.langDir = dir
	}
	a.setStatus(locales.LangDir(a.langDir))
}

func mustRead(p string) []byte {
	b, _ := os.ReadFile(p)
	return b
}

// --- boot ---

var (
	mainWin         *mygo.Window
	closeApproved   atomic.Bool
	closeDialogOpen atomic.Bool
	trayInst       *mygo.Tray

	trayClickMu     sync.Mutex
	trayClickTimer  *time.Timer
	trayQuitting    atomic.Bool
	trayMenuUntilMS atomic.Int64
)

func mainWindowRef() *mygo.Window { return mainWin }

// quitFromTray tears down tray/menu and exits. Fallback Exit(0) if Quit hangs
// on window OnClose (first click used to appear to do nothing).
func quitFromTray() {
	if trayQuitting.Swap(true) {
		return // already quitting
	}
	cancelTrayClickTimer()
	suppressTrayClicks(30 * time.Second)
	closeApproved.Store(true)
	// Remove tray first so the menu cannot reopen while quitting.
	if trayInst != nil {
		trayInst.Destroy()
		trayInst = nil
	}
	mygo.App.Quit()
	go func() {
		time.Sleep(700 * time.Millisecond)
		// Still alive → force terminate without further quit events.
		mygo.App.Exit(0)
	}()
}

// suppressTrayClicks ignores left-click handling until now+d (right-click / menu open).
func suppressTrayClicks(d time.Duration) {
	trayMenuUntilMS.Store(time.Now().Add(d).UnixMilli())
}

func trayClickSuppressed() bool {
	return time.Now().UnixMilli() < trayMenuUntilMS.Load()
}

// cancelTrayClickTimer drops a pending single-click menu timer so selecting a
// menu item (or right-click) cannot PopUpMenu again afterward.
func cancelTrayClickTimer() {
	trayClickMu.Lock()
	if trayClickTimer != nil {
		trayClickTimer.Stop()
		trayClickTimer = nil
	}
	trayClickMu.Unlock()
}

// handleTrayClick: left-click only (single → menu after delay, double → open).
// Right-click uses OnRightClick; system Menu-on-click is disabled to avoid double popup.
func handleTrayClick() {
	if trayQuitting.Load() || trayClickSuppressed() {
		return
	}
	trayClickMu.Lock()
	defer trayClickMu.Unlock()
	// Re-check after acquiring lock (right-click may have just suppressed).
	if trayQuitting.Load() || trayClickSuppressed() {
		return
	}
	if trayClickTimer != nil {
		trayClickTimer.Stop()
		trayClickTimer = nil
		showMain()
		return
	}
	trayClickTimer = time.AfterFunc(350*time.Millisecond, func() {
		trayClickMu.Lock()
		trayClickTimer = nil
		trayClickMu.Unlock()
		if trayQuitting.Load() || trayClickSuppressed() {
			return
		}
		if trayInst != nil {
			trayInst.PopUpMenu()
		}
	})
}

func main() {
	// Official updater window; manual checks only (no background polling).
	mygo.Use(updater.New(updater.Options{
		DisableAutomaticChecks: true,
	}))

	// Single instance: a second launch forwards to the first and shows its window.
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	mygo.App.OnSecondInstance(func(args []string, workingDir string) {
		showMain()
	})
	// Any quit path (tray, RoleQuit, OS) must not be cancelled by window OnClose.
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !e.SessionEnding {
			closeApproved.Store(true)
		}
	})

	// Prefer locale JSON on disk over the embedded catalog (hot-reloadable).
	if exe, err := os.Executable(); err == nil {
		if cat, dir, err := dynlang.Load(dynlang.DirCandidates(exe, userDataDir()), "zh-Hans"); err == nil && cat != nil {
			locales.Catalog = cat
			i18n.Register(cat)
			log.Printf("i18n: loaded catalogs from %s", dir)
		}
	}

	dataDir := userDataDir()
	imagesDir := filepath.Join(dataDir, "images")
	pluginDir := filepath.Join(dataDir, "plugins", "search")
	// also check install-relative plugins
	if exe, err := os.Executable(); err == nil {
		local := filepath.Join(filepath.Dir(exe), "plugins", "search")
		if fileExists(local) || dirExists(local) {
			pluginDir = local
		}
	}
	_ = os.MkdirAll(imagesDir, 0o755)
	_ = os.MkdirAll(pluginDir, 0o755)

	dbPath := filepath.Join(dataDir, "beetclip.db")
	st, err := store.Open(context.Background(), dbPath)
	if err != nil {
		log.Fatal(err)
	}
	local := search.NewLocal(st)
	rt := search.NewRouter(local)

	// Optional config.yaml: loaded at init; values written into settings store.
	applyConfigYAML(st)

	// discover sidecar binaries: install-relative, repo plugins/bin, user data plugins/search
	pluginDir = firstExistingDir(
		filepath.Join(dataDir, "plugins", "search"),
		filepath.Join(dataDir, "plugins", "bin"),
	)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		pluginDir = firstExistingDir(
			filepath.Join(dir, "plugins", "search"),
			filepath.Join(dir, "plugins", "bin"),
			filepath.Join(dir, "..", "plugins", "bin"),
			pluginDir,
		)
	}

	watcher := capture.NewWatcher(capture.Options{
		ImageDir:     imagesDir,
		MaxTextBytes: 1 << 20,
		IgnoreSelf:   true,
		Store:        st,
		Router:       rt,
		OnNewItem: func(it store.Item, created bool) {
			// refresh UI on main thread via window
			aRef := currentApp
			win := mainWin
			if aRef == nil || win == nil {
				return
			}
			win.Update(func() { aRef.refresh() })
		},
	})

	a := newApp(st, rt, watcher, imagesDir, pluginDir)
	currentApp = a

	// try restore backend
	if name, _ := st.GetSetting(context.Background(), settingBackend); name != "" && name != "local" {
		a.activateBackend(name)
	}

	mygo.App.WhenReady(func() {
		// tray — do NOT set TrayOptions.Menu (system would also popup on click,
		// stacking with our PopUpMenu → double menu). Attach menu explicitly.
		icon := trayPNG()
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: locales.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) {
				suppressTrayClicks(2 * time.Second)
				showMain()
			}},
			{Label: locales.CheckUpdates(), Click: func(*mygo.MenuItem, *mygo.Window) {
				suppressTrayClicks(2 * time.Second)
				updater.CheckForUpdates()
			}},
			{Label: locales.TrayPause(), Click: func(*mygo.MenuItem, *mygo.Window) {
				suppressTrayClicks(2 * time.Second)
				watcher.Pause()
				if a != nil {
					a.paused.Set(true)
					a.setStatus(locales.TrayPaused())
				}
			}},
			{Label: locales.TrayResume(), Click: func(*mygo.MenuItem, *mygo.Window) {
				suppressTrayClicks(2 * time.Second)
				watcher.Resume()
				if a != nil {
					a.paused.Set(false)
					a.setStatus(locales.TrayResumed())
				}
			}},
			mygo.Separator(),
			{
				Label: locales.QuitApp(),
				Click: func(*mygo.MenuItem, *mygo.Window) {
					quitFromTray()
				},
			},
		})
		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    icon,
			ToolTip: locales.TrayTooltip(),
		})
		if err != nil {
			log.Println("tray:", err)
		} else {
			tray.SetMenu(menu)
			trayInst = tray
			// Left click: single → delayed menu, double → open window.
			tray.OnClick(func() { handleTrayClick() })
			// Right click: menu only (suppress left-click timer so it cannot re-open).
			tray.OnRightClick(func() {
				cancelTrayClickTimer()
				suppressTrayClicks(3 * time.Second)
				if trayInst != nil {
					trayInst.PopUpMenu()
				}
			})
		}

		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:     "BeetClip",
			Width:     560,
			Height:     720,
			MinWidth:  400,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})

		// Close button behavior is configurable: ask / tray / quit.
		mainWin.OnClose(func(e *mygo.CloseEvent) {
			if closeApproved.Load() {
				return
			}
			mode := closeAsk
			if a != nil && a.closeAction != nil {
				mode = a.closeAction.Get()
			}
			switch mode {
			case closeTray:
				e.PreventDefault()
				mainWin.Hide()
				if a != nil {
					a.setStatus(locales.MinimizedToTray())
				}
				return
			case closeQuit:
				// Allow this window close; Quit is driven by tray/OS or after.
				closeApproved.Store(true)
				return
			default: // ask
				e.PreventDefault()
				if closeDialogOpen.Swap(true) {
					return
				}
				win := mainWin
				go func() {
					defer closeDialogOpen.Store(false)
					res, err := mygo.Dialog.Message(mygo.MessageOptions{
						Parent:        win,
						Type:          mygo.MessageQuestion,
						Title:         "BeetClip",
						Message:       locales.CloseDialogTitle(),
						Detail:        locales.CloseDialogDetail(),
						Buttons:       []string{locales.MinimizeToTray(), locales.QuitApp(), locales.Cancel()},
						DefaultButton: 0,
						CancelButton:  2,
					})
					if err != nil {
						return
					}
					switch res.Button {
					case 0:
						win.Hide()
						if a != nil {
							a.setStatus(locales.MinimizedToTray())
						}
					case 1:
						closeApproved.Store(true)
						mygo.App.Quit()
					default:
					}
				}()
			}
		})

		mainWin.Show()

		watcher.Start()
		a.registerHotkey()
		a.refresh()
		// Reconcile login item with the OS without clobbering a saved "on"
		// when SetOpenAtLogin has not been applied yet on this machine.
		if a != nil && a.openLogin != nil {
			if a.openLogin.Get() && !mygo.App.OpenAtLogin() {
				if err := mygo.App.SetOpenAtLogin(true); err != nil {
					log.Println("re-apply SetOpenAtLogin:", err)
				}
			}
			if !a.openLogin.Get() && mygo.App.OpenAtLogin() {
				a.openLogin.Set(true)
				_ = a.st.SetSetting(context.Background(), settingOpenLogin, "1")
			}
		}

		// periodic light refresh
		go func() {
			t := time.NewTicker(2 * time.Second)
			defer t.Stop()
			for range t.C {
				if mainWin != nil && currentApp != nil {
					w := mainWin
					aa := currentApp
					w.Update(func() { aa.refresh() })
				}
			}
		}()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	watcher.Stop()
	rt.Close()
	st.Close()
}

var currentApp *app

func showMain() {
	// Remember where focus was so item-click can paste into that input.
	if a := currentApp; a != nil {
		a.prevFocus = winutil.Foreground()
	}
	if mainWin != nil {
		mainWin.Show()
		mainWin.Focus()
	}
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func firstExistingDir(paths ...string) string {
	for _, p := range paths {
		if dirExists(p) {
			return p
		}
	}
	// create default under user data
	if len(paths) > 0 {
		_ = os.MkdirAll(paths[0], 0o755)
		return paths[0]
	}
	return "."
}

//go:embed resources/icon.png
var appIconPNG []byte

var trayIconOnce sync.Once
var trayIconBytes []byte

// trayPNG returns the taskbar/exe artwork, downscaled to 32×32 for the tray
// so the notification-area icon matches the taskbar image.
func trayPNG() []byte {
	trayIconOnce.Do(func() {
		trayIconBytes = scalePNG(appIconPNG, 32, 32)
	})
	return trayIconBytes
}

func scalePNG(src []byte, w, h int) []byte {
	img, err := png.Decode(bytes.NewReader(src))
	if err != nil {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	xdraw.ApproxBiLinear.Scale(dst, dst.Bounds(), img, img.Bounds(), xdraw.Src, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return src
	}
	return buf.Bytes()
}
