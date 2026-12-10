package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/beetclip/beetclip/internal/capture"
	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	settingHotkey   = "hotkey"
	settingLimit    = "history_limit"
	settingBackend  = "search_backend"
	settingMeiliURL = "meili_url"
	settingESURL    = "es_url"
	settingRedis    = "redis_addr"
	settingMemcache = "memcached_addr"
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
	backendName *ui.Signal[string]
	meiliURL    *ui.Signal[string]
	esURL       *ui.Signal[string]
	redisAddr   *ui.Signal[string]
	memAddr     *ui.Signal[string]
	limitStr    *ui.Signal[string]

	// favorite editor
	favOpen      *ui.Signal[bool]
	favItemID    *ui.Signal[string]
	favNote      *ui.Signal[string]
	favTags      *ui.Signal[string]
	favError     *ui.Signal[string]

	imagesDir string
	pluginDir string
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
	meili, _ := st.GetSetting(ctx, settingMeiliURL)
	es, _ := st.GetSetting(ctx, settingESURL)
	redis, _ := st.GetSetting(ctx, settingRedis)
	mem, _ := st.GetSetting(ctx, settingMemcache)

	return &app{
		st:           st,
		rt:           rt,
		w:            w,
		tab:          ui.NewSignal(0),
		query:        ui.NewSignal(""),
		items:        ui.NewStore([]store.Item{}),
		favorites:    ui.NewStore([]store.Item{}),
		status:       ui.NewSignal("就绪"),
		paused:       ui.NewSignal(false),
		hotkey:       ui.NewSignal(hk),
		backendName:  ui.NewSignal(backend),
		meiliURL:     ui.NewSignal(meili),
		esURL:        ui.NewSignal(es),
		redisAddr:    ui.NewSignal(redis),
		memAddr:      ui.NewSignal(mem),
		limitStr:     ui.NewSignal(limit),
		favOpen:      ui.NewSignal(false),
		favItemID:    ui.NewSignal(""),
		favNote:      ui.NewSignal(""),
		favTags:      ui.NewSignal(""),
		favError:     ui.NewSignal(""),
		imagesDir:    imagesDir,
		pluginDir:    pluginDir,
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
		a.status.Set("加载失败: " + err.Error())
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
func (a *app) copyToClipboard(it store.Item) {
	a.w.MarkSelfWrite()
	if it.Kind == store.KindImage && it.ImagePath != "" {
		data, err := os.ReadFile(it.ImagePath)
		if err == nil {
			if err := mygo.Clipboard.WriteImage(data); err == nil {
				a.setStatus("已复制图片")
				return
			}
		}
		a.setStatus("读取图片失败")
		return
	}
	mygo.Clipboard.WriteText(it.ContentText)
	a.setStatus("已复制")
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
		a.favError.Set("备注必填")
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
	a.setStatus("已收藏")
	a.refresh()
}

func (a *app) unfavorite(id string) {
	ctx := context.Background()
	_ = a.st.RemoveFavorite(ctx, id)
	if docs, err := a.st.ItemDocs(ctx, []string{id}); err == nil && len(docs) > 0 {
		_ = a.rt.Index(ctx, toDocs(docs))
	}
	a.setStatus("已取消收藏")
	a.refresh()
}

func (a *app) deleteItem(id string) {
	ctx := context.Background()
	_ = a.st.DeleteItem(ctx, id)
	_ = a.rt.Delete(ctx, []string{id})
	a.setStatus("已删除")
	a.refresh()
}

func (a *app) clearNonFav() {
	ctx := context.Background()
	n, _ := a.st.ClearNonFavorites(ctx)
	a.setStatus("已清空 " + strconv.FormatInt(n, 10) + " 条非收藏")
	a.refresh()
}

func (a *app) applySettings() {
	ctx := context.Background()
	_ = a.st.SetSetting(ctx, settingHotkey, strings.TrimSpace(a.hotkey.Get()))
	_ = a.st.SetSetting(ctx, settingMeiliURL, strings.TrimSpace(a.meiliURL.Get()))
	_ = a.st.SetSetting(ctx, settingESURL, strings.TrimSpace(a.esURL.Get()))
	_ = a.st.SetSetting(ctx, settingRedis, strings.TrimSpace(a.redisAddr.Get()))
	_ = a.st.SetSetting(ctx, settingMemcache, strings.TrimSpace(a.memAddr.Get()))
	if n, err := strconv.Atoi(strings.TrimSpace(a.limitStr.Get())); err == nil && n > 0 {
		a.st.SetLimit(n)
		_ = a.st.SetSetting(ctx, settingLimit, strconv.Itoa(n))
	}
	backend := strings.TrimSpace(a.backendName.Get())
	_ = a.st.SetSetting(ctx, settingBackend, backend)
	a.setStatus("设置已保存")
	// re-register hotkey
	a.registerHotkey()
	// restart sidecar so new URLs take effect
	a.activateBackend(backend)
}

// sidecarEnv builds process env from settings for the chosen backend.
func (a *app) sidecarEnv(name string) map[string]string {
	ctx := context.Background()
	env := map[string]string{}
	get := func(key string) string {
		v, _ := a.st.GetSetting(ctx, key)
		return v
	}
	// prefer live signal values (unsaved edits) then settings
	switch name {
	case "meilisearch":
		env["MEILI_URL"] = firstNonEmpty(a.meiliURL.Get(), get(settingMeiliURL))
		env["MEILI_KEY"] = get("meili_key")
	case "elasticsearch":
		env["ES_URL"] = firstNonEmpty(a.esURL.Get(), get(settingESURL))
		env["ES_API_KEY"] = get("es_api_key")
	case "redis":
		env["REDIS_ADDR"] = firstNonEmpty(a.redisAddr.Get(), get(settingRedis))
	case "memcached":
		env["MEMCACHED_ADDR"] = firstNonEmpty(a.memAddr.Get(), get(settingMemcache))
	}
	return env
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// activateBackend restarts sidecar for chosen backend name.
func (a *app) activateBackend(name string) {
	ctx := context.Background()
	name = strings.TrimSpace(name)
	a.backendName.Set(name)
	_ = a.st.SetSetting(ctx, settingBackend, name)

	// close existing
	_ = a.rt.Close()
	a.rt.SetActive(nil)
	// Router holds local; SetActive external
	if name == "" || name == "local" {
		a.setStatus("使用本地检索")
		return
	}
	path := findPluginBinary(a.pluginDir, name)
	if path == "" {
		a.setStatus("未找到插件: " + name + "（回退本地）")
		return
	}
	sc, err := search.StartSidecar(ctx, name, path, a.sidecarEnv(name))
	if err != nil {
		a.setStatus("启动失败: " + err.Error())
		a.rt.SetActive(nil)
		return
	}
	a.rt.SetActive(sc)
	// reindex all
	if ids, err := a.st.AllIDs(ctx); err == nil {
		if docs, err := a.st.ItemDocs(ctx, ids); err == nil {
			_ = a.rt.Index(ctx, toDocs(docs))
		}
	}
	a.setStatus("已启用后端: " + name)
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

func (a *app) registerHotkey() {
	hk := strings.TrimSpace(a.hotkey.Get())
	if hk == "" {
		return
	}
	mygo.GlobalShortcut.UnregisterAll()
	err := mygo.GlobalShortcut.Register(hk, func() {
		// show main window
		if win := mainWindowRef(); win != nil {
			win.Show()
			win.Focus()
		}
	})
	if err != nil {
		a.setStatus("快捷键注册失败: " + err.Error())
		log.Println("hotkey:", err)
	} else {
		a.setStatus("快捷键: " + hk)
	}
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
	ui.Column().Style(pageStyle).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Text("BeetClip").Style(titleSt)
			ui.Text(a.status).Style(muted)
		})

		ui.Segmented(a.tab, "历史", "收藏", "设置")

		ui.Show(func() bool { return a.tab.Get() == 0 }, func() { a.historyView() })
		ui.Show(func() bool { return a.tab.Get() == 1 }, func() { a.favoritesView() })
		ui.Show(func() bool { return a.tab.Get() == 2 }, func() { a.settingsView() })
	})

	// Favorite dialog
	ui.Dialog(a.favOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(360), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text("收藏条目").Style(s.FontWeight(s.Bold))
			ui.Text("备注（必填）").Style(muted)
			ui.TextInput(a.favNote).Placeholder("这条记录为什么重要…")
			ui.Text("标签（逗号分隔，可选）").Style(muted)
			ui.TextInput(a.favTags).Placeholder("工作, 待办")
			ui.Text(a.favError).Style(s.TextColor(s.Palette.Danger))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button("取消").OnClick(func() { a.favOpen.Set(false) })
				ui.PrimaryButton("保存收藏").OnClick(func() { a.saveFavorite() })
			})
		})
	})
}

func (a *app) historyView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.TextInput(a.query).Placeholder("搜索历史…").Style(s.Width(s.Fill)).OnChange(func() { a.refresh() })
			ui.Button("刷新").OnClick(func() { a.refresh() })
			ui.Button("清空非收藏").OnClick(func() { a.clearNonFav() })
		})

		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				list := a.items.Get()
				if len(list) == 0 {
					ui.Text("暂无历史。复制一些文本试试。").Style(muted)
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
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(8)).Children(func() {
		ui.Text("收藏必须带备注；标签可选。").Style(muted)
		ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
			ui.Dynamic(func() {
				list := a.favorites.Get()
				if len(list) == 0 {
					ui.Text("暂无收藏。").Style(muted)
					return
				}
				for _, it := range list {
					a.itemRow(it, true)
				}
			})
		})
	})
}

func (a *app) itemRow(it store.Item, showNote bool) {
	ui.Column().Style(cardSt).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			kind := "文本"
			if it.Kind == store.KindImage {
				kind = "图片"
			}
			ui.Textf("%s · %s", kind, it.LastSeenAt.Format("2006-01-02 15:04")).Style(muted)
			if it.IsFavorite {
				ui.Badge("已收藏")
			}
		})
		if it.Kind == store.KindImage && it.ThumbPath != "" {
			// best-effort image preview
			if bm, err := ui.DecodeBitmapScaled(mustRead(it.ThumbPath), 128); err == nil && bm != nil {
				ui.Image(bm).Style(s.Width(96), s.Height(96))
			} else {
				ui.Text("[图片]").Style(muted)
			}
		} else {
			ui.Text(it.Preview(200)).Style(s.Width(s.Fill))
		}
		if showNote && it.Note != "" {
			ui.Text("备注: "+it.Note).Style(muted)
			if len(it.Tags) > 0 {
				ui.Text("标签: "+strings.Join(it.Tags, ", ")).Style(muted)
			}
		}
		ui.Row().Style(s.Gap(6)).Children(func() {
			ui.PrimaryButton("复制").OnClick(func() { a.copyToClipboard(it) })
			if !it.IsFavorite {
				ui.Button("收藏").OnClick(func() { a.openFavorite(it) })
			} else {
				ui.Button("改备注").OnClick(func() { a.openFavorite(it) })
				ui.Button("取消收藏").OnClick(func() { a.unfavorite(it.ID) })
			}
			ui.Button("删除").OnClick(func() { a.deleteItem(it.ID) })
		})
	})
}

func (a *app) settingsView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
		ui.Text("通用").Style(s.FontWeight(s.Bold))
		ui.Row().Style(rowSt).Children(func() {
			ui.Text("全局快捷键").Style(s.Width(120))
			ui.TextInput(a.hotkey).Style(s.Width(s.Fill))
		})
		ui.Row().Style(rowSt).Children(func() {
			ui.Text("历史上限").Style(s.Width(120))
			ui.TextInput(a.limitStr).Style(s.Width(120))
		})

		ui.Text("检索后端").Style(s.FontWeight(s.Bold))
		ui.Row().Style(rowSt).Children(func() {
			ui.Text("当前").Style(s.Width(120))
			ui.Text(a.backendName).Style(s.Width(s.Fill))
		})
		ui.Row().Style(s.Gap(6)).Children(func() {
			ui.Button("本地 FTS").OnClick(func() { a.activateBackend("local") })
			ui.Button("meilisearch").OnClick(func() { a.activateBackend("meilisearch") })
			ui.Button("elasticsearch").OnClick(func() { a.activateBackend("elasticsearch") })
			ui.Button("redis").OnClick(func() { a.activateBackend("redis") })
			ui.Button("memcached").OnClick(func() { a.activateBackend("memcached") })
			ui.Button("mock").OnClick(func() { a.activateBackend("mock") })
		})
		ui.Row().Style(rowSt).Children(func() {
			ui.Text("Meilisearch URL").Style(s.Width(120))
			ui.TextInput(a.meiliURL).Placeholder("http://127.0.0.1:7700").Style(s.Width(s.Fill))
		})
		ui.Row().Style(rowSt).Children(func() {
			ui.Text("ES URL").Style(s.Width(120))
			ui.TextInput(a.esURL).Placeholder("http://127.0.0.1:9200").Style(s.Width(s.Fill))
		})
		ui.Row().Style(rowSt).Children(func() {
			ui.Text("Redis").Style(s.Width(120))
			ui.TextInput(a.redisAddr).Placeholder("127.0.0.1:6379").Style(s.Width(s.Fill))
		})
		ui.Row().Style(rowSt).Children(func() {
			ui.Text("Memcached").Style(s.Width(120))
			ui.TextInput(a.memAddr).Placeholder("127.0.0.1:11211").Style(s.Width(s.Fill))
		})

		ui.Text("说明").Style(s.FontWeight(s.Bold))
		ui.Text("· Meilisearch/Elasticsearch：全文检索 sidecar").Style(muted)
		ui.Text("· Redis：热点查询缓存 sidecar").Style(muted)
		ui.Text("· Memcached：仅查询结果 KV 缓存，不承担全文索引").Style(muted)
		ui.Text("· AI 整理历史：v1 不含，后续版本提供").Style(muted)

		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.PrimaryButton("保存设置").OnClick(func() { a.applySettings() })
			ui.Button("测试连接").OnClick(func() {
				// restart with current form values so URLs are applied, then health-check
				a.activateBackend(strings.TrimSpace(a.backendName.Get()))
				h := a.rt.Health(context.Background())
				if h.OK {
					a.setStatus("连接正常: " + a.backendName.Get())
				} else {
					a.setStatus("连接失败: " + h.Detail)
				}
			})
		})
	})
}

func mustRead(p string) []byte {
	b, _ := os.ReadFile(p)
	return b
}

// --- boot ---

var (
	mainWin *mygo.Window
)

func mainWindowRef() *mygo.Window { return mainWin }

func main() {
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
		// tray
		icon := trayPNG()
		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    icon,
			ToolTip: "BeetClip",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "打开 BeetClip", Click: func(*mygo.MenuItem, *mygo.Window) { showMain() }},
				{Label: "暂停捕获", Click: func(*mygo.MenuItem, *mygo.Window) {
					watcher.Pause()
					if a != nil {
						a.paused.Set(true)
						a.setStatus("已暂停捕获")
					}
				}},
				{Label: "恢复捕获", Click: func(*mygo.MenuItem, *mygo.Window) {
					watcher.Resume()
					if a != nil {
						a.paused.Set(false)
						a.setStatus("已恢复捕获")
					}
				}},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			}),
		})
		if err != nil {
			log.Println("tray:", err)
		}
		_ = tray

		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:     "BeetClip",
			Width:     560,
			Height:     720,
			MinWidth:  400,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(a.view),
		})
		mainWin.Show()

		watcher.Start()
		a.registerHotkey()
		a.refresh()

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

//go:embed tray.png
var trayIcon []byte

func trayPNG() []byte { return trayIcon }
