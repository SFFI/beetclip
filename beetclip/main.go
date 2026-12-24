package main

import (
	"bytes"
	"context"
	_ "embed"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	xdraw "golang.org/x/image/draw"

	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/internal/capture"
	"github.com/beetclip/beetclip/internal/dynlang"
	"github.com/beetclip/beetclip/internal/favorites"
	"github.com/beetclip/beetclip/internal/history"
	"github.com/beetclip/beetclip/internal/keytoast"
	"github.com/beetclip/beetclip/internal/plugin"
	"github.com/beetclip/beetclip/internal/plugs"
	"github.com/beetclip/beetclip/internal/search"
	"github.com/beetclip/beetclip/internal/settings"
	"github.com/beetclip/beetclip/internal/shell"
	"github.com/beetclip/beetclip/internal/store"
	"github.com/beetclip/beetclip/internal/winutil"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/updater"
	"github.com/egoist/mygo/ui"
)

var (
	mainWin         *mygo.Window
	closeApproved   atomic.Bool
	closeDialogOpen atomic.Bool
	trayInst        *mygo.Tray

	trayClickMu    sync.Mutex
	trayClickTimer *time.Timer
	trayQuitting   atomic.Bool
)

// quitFromTray tears down tray and exits. Exit(0) fallback if Quit stalls.
func quitFromTray() {
	if trayQuitting.Swap(true) {
		return
	}
	closeApproved.Store(true)
	if trayInst != nil {
		trayInst.Destroy()
		trayInst = nil
	}
	mygo.App.Quit()
	go func() {
		time.Sleep(700 * time.Millisecond)
		mygo.App.Exit(0)
	}()
}

// handleTrayClick: TrayOptions.Menu already shows the menu on click (incl.
// right-click). Only distinguishes double-click to open the main window.
func handleTrayClick() {
	if trayQuitting.Load() {
		return
	}
	trayClickMu.Lock()
	defer trayClickMu.Unlock()
	if trayClickTimer != nil {
		trayClickTimer.Stop()
		trayClickTimer = nil
		showMain()
		return
	}
	trayClickTimer = time.AfterFunc(300*time.Millisecond, func() {
		trayClickMu.Lock()
		trayClickTimer = nil
		trayClickMu.Unlock()
	})
}

func main() {
	defer func() {
		if r := recover(); r != nil {
			path, _ := mygo.App.Path(mygo.PathLogs)
			writePanicLog("main", path)
			writePanicLog("main", r)
		}
	}()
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
	var startupLangDir string
	if exe, err := os.Executable(); err == nil {
		if cat, dir, err := dynlang.Load(dynlang.DirCandidates(exe, appcore.UserDataDir()), "zh-Hans"); err == nil && cat != nil {
			locales.Catalog = cat
			i18n.Register(cat)
			startupLangDir = dir
			log.Printf("i18n: loaded catalogs from %s", dir)
		}
	}

	dataDir := appcore.UserDataDir()
	imagesDir := filepath.Join(dataDir, "images")
	_ = os.MkdirAll(imagesDir, 0o755)
	pluginDir := plugin.FirstExistingDir(
		filepath.Join(dataDir, "plugins", "search"),
		filepath.Join(dataDir, "plugins", "bin"),
	)
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		pluginDir = plugin.FirstExistingDir(
			filepath.Join(dir, "plugins", "search"),
			filepath.Join(dir, "plugins", "bin"),
			filepath.Join(dir, "..", "plugins", "bin"),
			pluginDir,
		)
	}
	_ = os.MkdirAll(pluginDir, 0o755)

	dbPath := filepath.Join(dataDir, "beetclip.db")
	st, err := store.Open(context.Background(), dbPath)
	if err != nil {
		log.Fatal(err)
	}
	local := search.NewLocal(st)
	rt := search.NewRouter(local)

	// Optional config.yaml: loaded at init; values written into settings store.
	appcore.ApplyConfigYAML(st)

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
			win.Update(func() { aRef.Refresh() })
		},
	})

	a := appcore.New(st, rt, watcher, imagesDir, pluginDir)
	if startupLangDir != "" {
		a.LangDir = startupLangDir
	}
	currentApp = a
	historyPanel := history.NewPanel(a)
	favoritesPanel := favorites.NewPanel(a)
	settingsPanel := settings.NewPanel(a)
	shellPanel := shell.NewPanel(a, historyPanel, favoritesPanel, settingsPanel, plugs.NewPanel(a))
	a.Quick = historyPanel.Quick()
	var stopKeyWatch func()

	// try restore backend
	if name, _ := st.GetSetting(context.Background(), appcore.SettingBackend); name != "" && name != "local" {
		a.ActivateBackend(name)
	}

	mygo.App.WhenReady(func() {
		// TrayOptions.Menu: system shows menu on click (incl. right-click).
		// Do not add OnRightClick/PopUpMenu — that caused double menus.
		icon := trayPNG()
		menu := mygo.NewMenu([]*mygo.MenuItem{
			{Label: locales.TrayOpen(), Click: func(*mygo.MenuItem, *mygo.Window) {
				showMain()
			}},
			{Label: locales.QuickPick(), Click: func(*mygo.MenuItem, *mygo.Window) {
				a.ShowQuickPicker()
			}},
			{Label: locales.CheckUpdates(), Click: func(*mygo.MenuItem, *mygo.Window) {
				updater.CheckForUpdates()
			}},
			{Label: locales.TrayPause(), Click: func(*mygo.MenuItem, *mygo.Window) {
				watcher.Pause()
				if a != nil {
					a.Paused.Set(true)
					a.SetStatus(locales.TrayPaused())
				}
			}},
			{Label: locales.TrayResume(), Click: func(*mygo.MenuItem, *mygo.Window) {
				watcher.Resume()
				if a != nil {
					a.Paused.Set(false)
					a.SetStatus(locales.TrayResumed())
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
		// 系统托盘
		tray, err := mygo.NewTray(mygo.TrayOptions{
			Icon:    icon,
			ToolTip: locales.TrayTooltip(),
			Menu:    menu,
		})
		if err != nil {
			log.Println("tray:", err)
		} else {
			trayInst = tray
			// Left click: single → delayed menu, double → open window.
			tray.OnClick(func() { handleTrayClick() })
		}

		mainWin = mygo.NewWindow(mygo.WindowOptions{
			Title:     "BeetClip",
			Width:     560,
			Height:    720,
			MinWidth:  400,
			MinHeight: 480,
			StateKey:  "main",
			Content:   ui.View(shellPanel.View),
		})

		// Close button behavior is configurable: ask / tray / quit.
		mainWin.OnClose(func(e *mygo.CloseEvent) {
			if closeApproved.Load() {
				return
			}
			mode := appcore.CloseAsk
			if a != nil && a.CloseAction != nil {
				mode = a.CloseAction.Get()
			}
			switch mode {
			case appcore.CloseTray:
				e.PreventDefault()
				mainWin.Hide()
				if a != nil {
					a.SetStatus(locales.MinimizedToTray())
				}
				return
			case appcore.CloseQuit:
				// Allow this window close; Quit is driven by tray/OS or after.
				closeApproved.Store(true)
				mygo.App.Quit()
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
							a.SetStatus(locales.MinimizedToTray())
						}
					case 1:
						closeApproved.Store(true)
						mygo.App.Quit()
					default:
					}
				}()
			}
		})

		a.Update = func(fn func()) {
			if mainWin != nil {
				mainWin.Update(fn)
			}
		}
		a.HideWindow = func() {
			if mainWin != nil {
				mainWin.Hide()
			}
		}
		a.OpenMain = showMain

		mainWin.Show()
		// Apply persisted theme + start quote ticker on the UI thread.
		mainWin.Update(func() {
			appcore.ApplyThemeLocked(a.ThemeName.Get())
			a.StartMottoTicker()
		})

		keyToastInst := keytoast.New()
		stopKeyWatch = winutil.WatchKeyChords(
			func() { keyToastInst.Notify(locales.ToastCopied()) },
			func() { keyToastInst.Notify(locales.ToastPasting()) },
			func() { keyToastInst.Notify(locales.ToastUndo()) },
			func() { keyToastInst.Notify(locales.ToastSaved()) },
		)

		watcher.Start()
		a.RegisterHotkey()
		a.Refresh()
		// Reconcile login item with the OS without clobbering a saved "on"
		// when SetOpenAtLogin has not been applied yet on this machine.
		if a != nil && a.OpenLogin != nil {
			if a.OpenLogin.Get() && !mygo.App.OpenAtLogin() {
				if err := mygo.App.SetOpenAtLogin(true); err != nil {
					log.Println("re-apply SetOpenAtLogin:", err)
				}
			}
			if !a.OpenLogin.Get() && mygo.App.OpenAtLogin() {
				a.OpenLogin.Set(true)
				_ = a.St.SetSetting(context.Background(), appcore.SettingOpenLogin, "1")
			}
		}

		// Periodic refresh: only when the window is on screen; skip when list
		// signature is unchanged so we do not rebuild UI every 2s (memory churn).
		go func() {
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			for range t.C {
				if mainWin == nil || currentApp == nil {
					continue
				}
				w := mainWin
				aa := currentApp
				if !w.IsVisible() {
					continue
				}
				w.Update(func() { aa.RefreshIfChanged() })
			}
		}()
	})

	if err := mygo.App.Run(); err != nil {
		writePanicLog("RUNTIME ERROR", err)
	}

	if stopKeyWatch != nil {
		stopKeyWatch()
	}
	watcher.Stop()
	rt.Close()
	st.Close()
}

var currentApp *appcore.App

func showMain() {
	// Remember where focus was so item-click can paste into that input.
	if a := currentApp; a != nil {
		a.PrevFocus = winutil.Foreground()
	}
	if mainWin != nil {
		mainWin.Show()
		mainWin.Focus()
	}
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
