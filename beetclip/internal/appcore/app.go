package appcore

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/beetclip/beetclip/internal/capture"
	"github.com/beetclip/beetclip/internal/configload"
	"github.com/beetclip/beetclip/internal/dynlang"
	"github.com/beetclip/beetclip/internal/plugin"
	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/beetclip/beetclip/internal/winutil"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// QuickPicker is the recent-copy popup shown by the global shortcut.
type QuickPicker interface {
	Show()
}

// RegisteredHotkey tracks the accelerator currently installed with the OS.
var RegisteredHotkey string

const (
	settingHotkey      = "hotkey"
	settingLimit       = "history_limit"
	SettingBackend     = "search_backend"
	SettingCloseAction = "close_action"
	SettingOpenLogin   = "open_at_login"
	settingTab         = "ui_tab"
)

// Close-button actions.
const (
	CloseAsk  = "ask"  // dialog: tray / quit / cancel
	CloseTray = "tray" // always minimize to tray
	CloseQuit = "quit" // always quit app
)

// app is the root UI state.
type App struct {
	St      *store.Store
	RT      *search.Router
	Watcher *capture.Watcher

	// panel / window state
	Tab              *ui.Signal[int]
	Query            *ui.Signal[string]
	FavQuery         *ui.Signal[string] // independent of history search
	Items            *ui.Store[[]store.Item]
	Favorites        *ui.Store[[]store.Item]
	Status           *ui.Signal[string]
	Paused           *ui.Signal[bool]
	Hotkey           *ui.Signal[string]
	HotkeyKS         *ui.Signal[ui.KeyShortcut]
	BackendName      *ui.Signal[string]
	ActivePlug       *ui.Signal[string] // "local" or plugin name currently running
	LimitStr         *ui.Signal[string]
	MoreAvail        *ui.Signal[bool]
	ListScroll       *ui.ScrollState
	FavScroll        *ui.ScrollState
	ListRows         []ui.Element
	FavRows          []ui.Element
	ListMetrics      RowMetrics
	FavMetrics       RowMetrics
	Quick            QuickPicker
	CloseAction      *ui.Signal[string] // ask | tray | quit
	OpenLogin        *ui.Signal[bool]   // start at login
	HKRecording      *ui.Signal[bool]   // hotkey field recording
	HKDisplay        *ui.Signal[string] // hotkey field text
	ThemeName        *ui.Signal[string] // default | cny
	Motto            *ui.Signal[string] // header quote
	PoemIntervalMin  *ui.Signal[int]
	PoemIntervalText *ui.Signal[string]
	mottoRunning     atomic.Bool

	// favorite editor
	FavOpen   *ui.Signal[bool]
	FavItemID *ui.Signal[string]
	FavNote   *ui.Signal[string]
	FavTags   *ui.Signal[string]
	FavError  *ui.Signal[string]

	// plugin settings dialog (schema comes from the sidecar)
	PlugOpen    *ui.Signal[bool]
	PlugTitle   *ui.Signal[string]
	PlugName    *ui.Signal[string]
	PlugError   *ui.Signal[string]
	PlugFields  *ui.Store[[]PluginField]
	PlugTesting *ui.Signal[bool]
	PlugSidecar *search.Sidecar

	// plugin import (zip) dialog + scan report
	ImportOpen     *ui.Signal[bool]
	ImportTitle    *ui.Signal[string]
	ImportError    *ui.Signal[string]
	ImportLines    *ui.Store[[]string]
	ImportLevel    *ui.Signal[string] // pass|warn|fail
	ImportPending  *plugin.ImportResult
	ImportZipPath  string
	importInFlight atomic.Bool

	ImagesDir string
	PluginDir string
	ConfigDir string
	LangDir   string
	// LangRev bumps when language catalogs on disk change (UI refresh trigger).
	LangRev *ui.Signal[int]
	// prevFocus is the window focused before BeetClip was shown (for paste).
	PrevFocus uintptr

	// UI integration callbacks, supplied by the composition root.
	Update     func(func())
	HideWindow func()
	OpenMain   func()
}

// langCandidates returns directories to load locale JSON from.
func (a *App) LangCandidates() []string {
	exe, _ := os.Executable()
	return dynlang.DirCandidates(exe, UserDataDir())
}

// PluginField is one row in the dynamic plugin settings dialog.
type PluginField struct {
	Key         string
	Label       string
	Type        string
	Placeholder string
	Secret      bool
	Value       *ui.Signal[string]
}

func UserDataDir() string {
	if p, err := mygo.App.Path(mygo.PathUserData); err == nil && p != "" {
		return p
	}
	exe, _ := os.Executable()
	return filepath.Join(filepath.Dir(exe), "data")
}

func New(st *store.Store, rt *search.Router, w *capture.Watcher, imagesDir, pluginDir string) *App {
	ctx := context.Background()
	hk, _ := st.GetSetting(ctx, settingHotkey)
	if hk == "" {
		hk = "Ctrl+Shift+V"
	}
	limit, _ := st.GetSetting(ctx, settingLimit)
	if limit == "" {
		limit = "500"
	}
	backend, _ := st.GetSetting(ctx, SettingBackend)
	closeAct, _ := st.GetSetting(ctx, SettingCloseAction)
	switch closeAct {
	case CloseTray, CloseQuit, CloseAsk:
	default:
		closeAct = CloseAsk
	}
	// Prefer stored preference; sync from OS when the app is ready (avoid
	// blocking in unit tests where the main loop is not running).
	openLogin := false
	if v, _ := st.GetSetting(ctx, SettingOpenLogin); v == "1" {
		openLogin = true
	}
	themeID := ThemeStar // 满天星紫 default
	if v, err := st.GetSetting(ctx, SettingTheme); err == nil && strings.TrimSpace(v) != "" {
		themeID = NormalizeTheme(v)
	}
	poemMin := loadPoemInterval(st)

	var ks ui.KeyShortcut
	if parsed, err := ui.ParseKeyShortcut(hk); err == nil {
		ks = parsed
	}

	cfgDir := filepath.Join(UserDataDir(), "plugin-config")
	_ = os.MkdirAll(cfgDir, 0o755)

	return &App{
		St:               st,
		RT:               rt,
		Watcher:          w,
		Tab:              ui.NewSignal(0),
		Query:            ui.NewSignal(""),
		FavQuery:         ui.NewSignal(""),
		Items:            ui.NewStore([]store.Item{}),
		Favorites:        ui.NewStore([]store.Item{}),
		Status:           ui.NewSignal(locales.Ready()),
		Paused:           ui.NewSignal(false),
		Hotkey:           ui.NewSignal(hk),
		HotkeyKS:         ui.NewSignal(ks),
		BackendName:      ui.NewSignal(backend),
		ActivePlug:       ui.NewSignal(firstNonEmpty(backend, "local")),
		LimitStr:         ui.NewSignal(limit),
		MoreAvail:        ui.NewSignal(true),
		ListScroll:       ui.NewScrollState(),
		FavScroll:        ui.NewScrollState(),
		CloseAction:      ui.NewSignal(closeAct),
		OpenLogin:        ui.NewSignal(openLogin),
		HKRecording:      ui.NewSignal(false),
		HKDisplay:        ui.NewSignal(hkDisplayFor(hk)),
		FavOpen:          ui.NewSignal(false),
		FavItemID:        ui.NewSignal(""),
		FavNote:          ui.NewSignal(""),
		FavTags:          ui.NewSignal(""),
		FavError:         ui.NewSignal(""),
		PlugOpen:         ui.NewSignal(false),
		PlugTitle:        ui.NewSignal(""),
		PlugName:         ui.NewSignal(""),
		PlugError:        ui.NewSignal(""),
		PlugFields:       ui.NewStore([]PluginField{}),
		PlugTesting:      ui.NewSignal(false),
		ImportOpen:       ui.NewSignal(false),
		ImportTitle:      ui.NewSignal(""),
		ImportError:      ui.NewSignal(""),
		ImportLines:      ui.NewStore([]string{}),
		ImportLevel:      ui.NewSignal("pass"),
		LangRev:          ui.NewSignal(0),
		ThemeName:        ui.NewSignal(themeID),
		Motto:            ui.NewSignal("BeetClip"),
		PoemIntervalMin:  ui.NewSignal(poemMin),
		PoemIntervalText: ui.NewSignal(strconv.Itoa(poemMin)),
		ImagesDir:        imagesDir,
		PluginDir:        pluginDir,
		ConfigDir:        cfgDir,
	}
}

func (a *App) Refresh() {
	// Marshal all signal writes: Refresh can run from scroll/search paths
	// and must not mutate the reactive graph outside Handle.
	a.updateUI(a.refreshLocked)
}

func (a *App) refreshLocked() {
	ctx := context.Background()
	q := a.Query.Get()
	fq := a.FavQuery.Get()
	limit := pageSize

	// Prefer SearchRouter so external full-text backends actually serve queries.
	var list []store.Item
	var err error
	if search.NormalizeQuery(q) != "" && a.RT != nil {
		res, serr := a.RT.Search(ctx, q, limit)
		if serr == nil {
			ids := make([]string, 0, len(res.Hits))
			for _, h := range res.Hits {
				ids = append(ids, h.ID)
			}
			list, err = a.St.ListByIDs(ctx, ids)
			a.BackendName.Set(res.Backend)
		} else {
			list, err = a.St.ListPage(ctx, q, false, limit, 0)
		}
	} else {
		list, err = a.St.ListPage(ctx, q, false, limit, 0)
	}
	if err != nil {
		a.Status.Set(locales.LoadFailed(err.Error()))
		return
	}
	a.ResetListWindow()
	a.MoreAvail.Set(len(list) >= pageSize)
	a.Items.Set(list)
	a.refreshFavoritesLocked(ctx, fq, limit)
	if a.RT != nil {
		a.BackendName.Set(a.RT.ActiveName())
	}
}

// RefreshFavorites reloads only the favorites list (history search does not filter it).
func (a *App) RefreshFavorites() {
	a.updateUI(func() {
		ctx := context.Background()
		fq := a.FavQuery.Get()
		favs, err := a.St.ListPage(ctx, fq, true, pageSize, 0)
		if err != nil {
			a.Status.Set(locales.LoadFailed(err.Error()))
			return
		}
		a.ResetFavWindow()
		a.Favorites.Set(favs)
	})
}

func (a *App) refreshFavoritesLocked(ctx context.Context, fq string, limit int) {
	favs, err := a.St.ListPage(ctx, fq, true, limit, 0)
	if err == nil {
		a.ResetFavWindow()
		a.Favorites.Set(favs)
	}
}

func (a *App) SetStatus(msg string) {
	if a == nil {
		return
	}
	// Always marshal to the UI thread: Status.Set from a goroutine races
	// the reactive graph and corrupts Tab click (nil subscriber).
	a.updateUI(func() {
		a.Status.Set(msg)
	})
}

// copyToClipboard writes item payload and marks self-write.
func (a *App) CopyToClipboard(it store.Item) bool {
	a.Watcher.MarkSelfWrite()
	if it.Kind == store.KindImage && it.ImagePath != "" {
		data, err := os.ReadFile(it.ImagePath)
		if err == nil {
			if err := mygo.Clipboard.WriteImage(data); err == nil {
				a.SetStatus(locales.CopiedImage())
				return true
			}
		}
		a.SetStatus(locales.ReadImageFailed())
		return false
	}
	mygo.Clipboard.WriteText(it.ContentText)
	a.SetStatus(locales.Copied())
	return true
}

// onItemClick copies the item; if the previous focus was a text input,
// pastes into it and minimizes BeetClip to the tray.
func (a *App) OnItemClick(it store.Item) {
	if !a.CopyToClipboard(it) {
		return
	}
	prev := a.PrevFocus
	if prev == 0 {
		prev = winutil.Foreground()
	}
	if winutil.IsPasteTarget(prev) {
		// Brief delay so clipboard write settles before Ctrl+V.
		go func(hwnd uintptr) {
			time.Sleep(80 * time.Millisecond)
			if winutil.PasteInto(hwnd) {
				if a.HideWindow != nil {
					a.HideWindow()
				}
				a.SetStatus(locales.MinimizedToTray())
			}
		}(prev)
	}
}

func (a *App) OpenFavorite(it store.Item) {
	a.FavItemID.Set(it.ID)
	a.FavNote.Set(it.Note)
	tags := strings.Join(it.Tags, ", ")
	a.FavTags.Set(tags)
	a.FavError.Set("")
	a.FavOpen.Set(true)
}

func (a *App) SaveFavorite() {
	id := a.FavItemID.Get()
	note := strings.TrimSpace(a.FavNote.Get())
	if note == "" {
		a.FavError.Set(locales.NoteRequired())
		return
	}
	var tags []string
	for _, t := range strings.Split(a.FavTags.Get(), ",") {
		t = strings.TrimSpace(t)
		if t != "" {
			tags = append(tags, t)
		}
	}
	ctx := context.Background()
	if err := a.St.AddFavorite(ctx, id, note, tags); err != nil {
		a.FavError.Set(err.Error())
		return
	}
	// index update
	if docs, err := a.St.ItemDocs(ctx, []string{id}); err == nil && len(docs) > 0 {
		_ = a.RT.Index(ctx, toDocs(docs))
	}
	a.FavOpen.Set(false)
	a.SetStatus(locales.Favorited())
	a.Refresh()
}

func (a *App) Unfavorite(id string) {
	ctx := context.Background()
	_ = a.St.RemoveFavorite(ctx, id)
	if docs, err := a.St.ItemDocs(ctx, []string{id}); err == nil && len(docs) > 0 {
		_ = a.RT.Index(ctx, toDocs(docs))
	}
	a.SetStatus(locales.Unfavorited())
	a.Refresh()
}

func (a *App) DeleteItem(id string) {
	ctx := context.Background()
	_ = a.St.DeleteItem(ctx, id)
	_ = a.RT.Delete(ctx, []string{id})
	a.SetStatus(locales.Deleted())
	a.Refresh()
}

func (a *App) ClearNonFav() {
	ctx := context.Background()
	n, _ := a.St.ClearNonFavorites(ctx)
	a.SetStatus(locales.ClearedNonFav(int(n)))
	a.Refresh()
}

func (a *App) ApplySettings() {
	ctx := context.Background()
	_ = a.St.SetSetting(ctx, settingHotkey, strings.TrimSpace(a.Hotkey.Get()))
	if n, err := strconv.Atoi(strings.TrimSpace(a.LimitStr.Get())); err == nil && n > 0 {
		a.St.SetLimit(n)
		_ = a.St.SetSetting(ctx, settingLimit, strconv.Itoa(n))
	}
	backend := strings.TrimSpace(a.BackendName.Get())
	_ = a.St.SetSetting(ctx, SettingBackend, backend)
	ca := strings.TrimSpace(a.CloseAction.Get())
	if ca != CloseAsk && ca != CloseTray && ca != CloseQuit {
		ca = CloseAsk
	}
	_ = a.St.SetSetting(ctx, SettingCloseAction, ca)
	// UI selections restored on next launch.
	_ = a.St.SetSetting(ctx, settingTab, strconv.Itoa(a.Tab.Get()))
	a.SetPoemIntervalMin(a.PoemIntervalMinutes())
	// Login item
	wantLogin := a.OpenLogin.Get()
	_ = a.St.SetSetting(ctx, SettingOpenLogin, BoolSetting(wantLogin))
	if err := mygo.App.SetOpenAtLogin(wantLogin); err != nil {
		log.Println("SetOpenAtLogin:", err)
		a.SetStatus("寮€鏈鸿嚜鍚缃け璐? " + err.Error())
		// resync switch with system reality
		a.OpenLogin.Set(mygo.App.OpenAtLogin())
		_ = a.St.SetSetting(ctx, SettingOpenLogin, BoolSetting(mygo.App.OpenAtLogin()))
	}

	a.SetStatus(locales.SettingsSaved())
	a.RegisterHotkey()
	a.ActivateBackend(backend)
}

func BoolSetting(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

// applyConfigYAML loads config.yaml (exe dir or user data) and fills settings
// that are not yet stored. Values already saved from the UI win, so a shipped
// template like close_action: ask cannot overwrite the user's "tray" choice.
func ApplyConfigYAML(st *store.Store) {
	exe, _ := os.Executable()
	f, path, err := configload.Load(configload.Paths(exe, UserDataDir()))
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
		setIfEmpty(SettingCloseAction, configload.NormalizeCloseAction(f.CloseAction))
	}
	if f.OpenAtLogin != nil {
		setIfEmpty(SettingOpenLogin, BoolSetting(*f.OpenAtLogin))
	}
	setIfEmpty(settingHotkey, strings.TrimSpace(f.Hotkey))
	if f.HistoryLimit > 0 {
		setIfEmpty(settingLimit, strconv.Itoa(f.HistoryLimit))
	}
	setIfEmpty(SettingBackend, strings.TrimSpace(f.SearchBackend))
}

// sidecarEnv only points plugins at the shared config directory; each plugin
// owns its own settings file under that directory.
func (a *App) SidecarEnv(name string) map[string]string {
	return plugin.Env(a.ConfigDir)
}

// ensureSidecar returns the running sidecar for name, or starts one.
// When name is the active backend, the existing process is reused (not closed by settings UI).
func (a *App) EnsureSidecar(name string) (*search.Sidecar, error) {
	if name == "" || name == "local" {
		return nil, fmt.Errorf("%s", locales.LocalNoPluginSettings())
	}
	// Reuse already-running active sidecar to avoid duplicate processes.
	if b := a.RT.ActiveBackend(); b != nil {
		if sc, ok := b.(*search.Sidecar); ok && sc.Name() == name {
			return sc, nil
		}
	}
	path := plugin.FindBinary(a.PluginDir, name)
	if path == "" {
		return nil, fmt.Errorf("%s", locales.PluginNotFound(name))
	}
	return search.StartSidecar(context.Background(), name, path, a.SidecarEnv(name))
}

// isPluginRunning reports whether a sidecar for name is the active backend.
func (a *App) IsPluginRunning(name string) bool {
	if name == "" || name == "local" {
		return a.ActivePlug.Get() == "local"
	}
	return a.RT.IsActive(name) && a.ActivePlug.Get() == name
}

// openPluginSettings loads schema+values from the plugin and shows its dialog.
func (a *App) OpenPluginSettings(name string) {
	if name == "" || name == "local" {
		a.SetStatus(locales.LocalNoPluginSettings())
		return
	}
	a.PlugName.Set(name)
	a.PlugTitle.Set(locales.PluginSettingsTitle(name))
	a.PlugError.Set("")
	a.PlugFields.Set(nil)
	a.PlugOpen.Set(true)

	go func() {
		sc, err := a.EnsureSidecar(name)
		if err != nil {
			a.updateUI(func() { a.PlugError.Set(err.Error()) })
			return
		}
		// Keep temporary sidecar until dialog closes; store on app for save.
		ctx := context.Background()
		schema, err := sc.SettingsSchemaRPC(ctx)
		if err != nil {
			_ = sc.Close()
			a.updateUI(func() { a.PlugError.Set(err.Error()) })
			return
		}
		values, _ := sc.GetSettingsRPC(ctx)
		fields := make([]PluginField, 0, len(schema.Fields))
		for _, f := range schema.Fields {
			val := values[f.Key]
			if val == "" {
				val = f.Default
			}
			fields = append(fields, PluginField{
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
		a.updateUI(func() {
			a.PlugTitle.Set(title)
			a.PlugFields.Set(fields)
			a.PlugSidecar = sc // kept until save/close
		})
	}()
}

func (a *App) SavePluginSettings() {
	name := a.PlugName.Get()
	sc := a.PlugSidecar
	if sc == nil {
		// restart and save via new process
		go func() {
			tmp, err := a.EnsureSidecar(name)
			if err != nil {
				a.updateUI(func() { a.PlugError.Set(err.Error()) })
				return
			}
			a.DoSavePluginSettings(tmp, name)
			_ = tmp.Close()
		}()
		return
	}
	go a.DoSavePluginSettings(sc, name)
}

func (a *App) DoSavePluginSettings(sc *search.Sidecar, name string) {
	values := map[string]string{}
	for _, f := range a.PlugFields.Peek() {
		if f.Value != nil {
			// Peek: this runs on a goroutine; Get would race the reactive graph.
			values[f.Key] = f.Value.Peek()
		}
	}
	ctx := context.Background()
	if err := sc.SetSettingsRPC(ctx, values); err != nil {
		a.updateUI(func() { a.PlugError.Set(err.Error()) })
		return
	}
	// If this backend is active, restart so new settings load.
	// DoSavePluginSettings runs on a goroutine — marshal all UI/state writes.
	a.updateUI(func() {
		active := a.BackendName.Get()
		a.PlugOpen.Set(false)
		a.SetStatus(locales.PluginSettingsSaved(name))
		if a.PlugSidecar != nil && a.PlugSidecar != sc {
			_ = a.PlugSidecar.Close()
		}
		a.PlugSidecar = nil
		if active == name {
			a.ActivateBackend(name)
		}
	})
}

func (a *App) ClosePluginSettings() {
	if a.PlugSidecar != nil {
		// Never kill the active backend's process when closing the dialog.
		active := a.RT.ActiveBackend()
		if active == nil || a.PlugSidecar != active {
			_ = a.PlugSidecar.Close()
		}
		a.PlugSidecar = nil
	}
	a.PlugOpen.Set(false)
}

// updateUI runs fn on the main window's UI thread when available.
func (a *App) updateUI(fn func()) {
	if a.Update != nil {
		a.Update(fn)
		return
	}
	fn()
}

// activateBackend restarts sidecar for chosen backend name.
// Skips restart when that plugin is already running (unless force).
func (a *App) ActivateBackend(name string) {
	a.ActivateBackendForce(name, false)
}

func (a *App) ActivateBackendForce(name string, force bool) {
	ctx := context.Background()
	name = strings.TrimSpace(name)
	if name == "" {
		name = "local"
	}

	// Already running this backend — do not spawn a duplicate.
	if !force && a.IsPluginRunning(name) {
		h := a.RT.Health(ctx)
		if name == "local" || h.OK {
			a.BackendName.Set(name)
			a.ActivePlug.Set(name)
			_ = a.St.SetSetting(ctx, SettingBackend, name)
			if name == "local" {
				a.SetStatus(locales.LocalAlreadyRunning())
			} else {
				a.SetStatus(locales.AlreadyRunning(name))
			}
			return
		}
		// unhealthy → fall through and restart
	}

	a.BackendName.Set(name)
	a.ActivePlug.Set(name)
	_ = a.St.SetSetting(ctx, SettingBackend, name)

	// close existing external sidecar
	_ = a.RT.Close()
	a.RT.SetActive(nil)

	if name == "local" {
		a.SetStatus(locales.UsingLocal())
		return
	}
	path := plugin.FindBinary(a.PluginDir, name)
	if path == "" {
		a.SetStatus(locales.PluginMissingFallback(name))
		a.ActivePlug.Set("local")
		return
	}
	sc, err := search.StartSidecar(ctx, name, path, a.SidecarEnv(name))
	if err != nil {
		a.SetStatus(locales.StartFailed(err.Error()))
		a.RT.SetActive(nil)
		a.ActivePlug.Set("local")
		return
	}
	a.RT.SetActive(sc)
	a.ActivePlug.Set(name)
	// reindex all
	if ids, err := a.St.AllIDs(ctx); err == nil {
		if docs, err := a.St.ItemDocs(ctx, ids); err == nil {
			_ = a.RT.Index(ctx, toDocs(docs))
		}
	}
	a.SetStatus(locales.StartedBackend(name))
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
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

func hkDisplayFor(acc string) string {
	if strings.TrimSpace(acc) == "" {
		return ""
	}
	return acc
}

// applyHotkeyString saves and registers an accelerator string (e.g. Ctrl+`).
func (a *App) ApplyHotkeyString(acc string) {
	acc = strings.TrimSpace(acc)
	ctx := context.Background()
	a.Hotkey.Set(acc)
	a.HKDisplay.Set(hkDisplayFor(acc))
	_ = a.St.SetSetting(ctx, settingHotkey, acc)
	a.RegisterHotkey()
}

// formatAccelerator builds a GlobalShortcut accelerator string, including keys
// MyGo's keyName omits (e.g. backquote / Ctrl+`).
func (a *App) ShowQuickPicker() {
	if a.Quick != nil {
		a.Quick.Show()
		return
	}
	if a.OpenMain != nil {
		a.OpenMain()
	}
}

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

// captureHotkeyEvent records a shortcut from OnKey (includes Ctrl+`).
func (a *App) CaptureHotkeyEvent(e ui.KeyEvent) bool {
	if !a.HKRecording.Get() {
		return false
	}
	switch e.Key {
	case ui.KeyEscape:
		a.HKRecording.Set(false)
		a.HKDisplay.Set(hkDisplayFor(a.Hotkey.Get()))
		a.SetStatus(locales.HotkeyUnset())
		return true
	case ui.KeyBackspace, ui.KeyDelete:
		if e.Mods == 0 {
			a.HKRecording.Set(false)
			a.ApplyHotkeyString("")
			a.SetStatus(locales.HotkeyCleared())
			return true
		}
	case ui.KeyUnknown:
		return true
	}
	hasMod := e.Mods&(ui.Ctrl|ui.Alt|ui.Super) != 0
	isF := e.Key >= ui.KeyF1 && e.Key <= ui.KeyF12
	if !hasMod && !isF {
		return true
	}
	acc := formatAccelerator(e.Mods, e.Key)
	if acc == "" {
		return true
	}
	if ks, err := ui.ParseKeyShortcut(acc); err == nil {
		a.HotkeyKS.Set(ks)
	}
	a.HKRecording.Set(false)
	a.ApplyHotkeyString(acc)
	return true
}

func (a *App) RegisterHotkey() {
	hk := strings.TrimSpace(a.Hotkey.Get())
	if RegisteredHotkey != "" {
		mygo.GlobalShortcut.Unregister(RegisteredHotkey)
		RegisteredHotkey = ""
	}
	if hk == "" {
		a.SetStatus(locales.HotkeyUnset())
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
			a.ShowQuickPicker()
		})
		if err == nil {
			RegisteredHotkey = acc
			a.Hotkey.Set(acc)
			a.SetStatus(locales.HotkeyActive(acc))
			return
		}
		lastErr = err
		mygo.GlobalShortcut.Unregister(acc)
	}
	msg := locales.HotkeyRegisterFailed()
	if lastErr != nil {
		msg = locales.HotkeyRegisterFailedWith(lastErr.Error())
	}
	a.SetStatus(msg)
	log.Println("Hotkey:", lastErr)
}
