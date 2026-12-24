package settings

import (
	"context"
	"log"
	"strconv"
	"strings"

	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/updater"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panel renders the settings page and plugin settings dialog.
type Panel struct {
	app *appcore.App
}

// NewPanel creates the settings panel.
func NewPanel(a *appcore.App) *Panel { return &Panel{app: a} }

// labelFor returns the autonym for a language tag.
func labelFor(tag string) string {
	if n := i18n.Autonym(tag); n != "" {
		return n
	}
	return tag
}

// versionLabel returns the running version, prefixed with v.
func versionLabel() string {
	v := strings.TrimSpace(mygo.App.Version())
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "v") || strings.HasPrefix(v, "V") {
		return v
	}
	return "v" + v
}

func (p *Panel) View() {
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
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(locales.General()).Style(s.FontWeight(s.Bold))
					ui.Text(versionLabel()).Style(muted)
				})

				// Language switcher — buttons from catalogs on disk / built-in.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.Language()).Style(muted)
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						ui.Dynamic(func() {
							// Depend on LangRev so reload refreshes the button list.
							_ = p.app.LangRev.Get()
							tags := p.app.LanguageTags()
							for _, tag := range tags {
								tag := tag
								label := labelFor(tag)
								ui.Button(label).Style(s.MinWidth(110)).OnClick(func() {
									mygo.App.SetLocale(tag)
									p.app.SetStatus(locales.Language() + ": " + label)
								})
							}
						})
						ui.Button(locales.ReloadLanguages()).Style(s.MinWidth(160)).OnClick(func() {
							p.app.ReloadLanguages()
						})
					})
				})

				// Field styled like MyGo ShortcutRecorder (input look) but with
				// OnKey so Ctrl+` works — ShortcutRecorder swallows KeyBackquote.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.GlobalHotkey()).Style(muted)
					ui.TextInput(p.app.HKDisplay).
						ReadOnly(true).
						Placeholder(locales.ClickToRecord()).
						OnClick(func() {
							p.app.HKRecording.Set(true)
							p.app.HKDisplay.Set(locales.HotkeyRecording())
							if appcore.RegisteredHotkey != "" {
								mygo.GlobalShortcut.Unregister(appcore.RegisteredHotkey)
								appcore.RegisteredHotkey = ""
							}
							p.app.SetStatus(locales.HotkeyRecording())
						}).
						OnKey(func(e ui.KeyEvent) bool {
							return p.app.CaptureHotkeyEvent(e)
						}).
						Style(s.Width(s.Fill), s.MaxWidth(s.Fill), s.MinWidth(140))
				})

				// Login item — save immediately when the switch changes.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.OpenAtLogin()).Style(muted)
					loginInit := false
					ui.Watch(func() bool { return p.app.OpenLogin.Get() }, func(v, prev bool) {
						if !loginInit {
							loginInit = true
							return
						}
						if v == prev {
							return
						}
						ctx := context.Background()
						_ = p.app.St.SetSetting(ctx, appcore.SettingOpenLogin, appcore.BoolSetting(v))
						if err := mygo.App.SetOpenAtLogin(v); err != nil {
							log.Println("SetOpenAtLogin:", err)
							p.app.SetStatus("开机自启设置失败: " + err.Error())
							p.app.OpenLogin.Set(mygo.App.OpenAtLogin())
							_ = p.app.St.SetSetting(ctx, appcore.SettingOpenLogin, appcore.BoolSetting(mygo.App.OpenAtLogin()))
							return
						}
						p.app.SetStatus(locales.SettingsSaved())
					})
					ui.Switch(p.app.OpenLogin, locales.OpenAtLogin())
				})

				// 历史上限
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.HistoryLimit()).Style(muted)
					ui.TextInput(p.app.LimitStr).Style(s.Width(160), s.MaxWidth(s.Fill))
				})

				// Header quote refresh interval (minutes)
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.PoemInterval()).Style(muted)
					ui.TextInput(p.app.PoemIntervalText).
						Style(s.Width(160), s.MaxWidth(s.Fill)).
						OnChange(func() {
							n, err := strconv.Atoi(strings.TrimSpace(p.app.PoemIntervalText.Get()))
							if err != nil || n < 1 {
								return
							}
							p.app.SetPoemIntervalMin(n)
							p.app.SetStatus(locales.SettingsSaved())
						})
					ui.Text(locales.PoemIntervalHint()).Style(muted)
				})

				// Close-button behavior: ask | tray | quit
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.CloseAction()).Style(muted)
					ui.Dynamic(func() {
						cur := p.app.CloseAction.Get()
						opt := func(label, mode string) {
							isOn := cur == mode
							btn := ui.Button(label).Style(s.MinWidth(120))
							if isOn {
								btn = btn.Style(s.MinWidth(120), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
							}
							btn.OnClick(func() {
								p.app.CloseAction.Set(mode)
								// Persist immediately (not only on 保存通用设置).
								_ = p.app.St.SetSetting(context.Background(), appcore.SettingCloseAction, mode)
								p.app.SetStatus(locales.SettingsSaved())
							})
						}
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							opt(locales.CloseAsk(), appcore.CloseAsk)
							opt(locales.CloseTray(), appcore.CloseTray)
							opt(locales.CloseQuit(), appcore.CloseQuit)
						})
					})
				})

				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.PrimaryButton(locales.SaveGeneral()).OnClick(func() { p.app.ApplySettings() })
					ui.Button(locales.CheckUpdates()).OnClick(func() {
						updater.CheckForUpdates()
					})
				})
			})
		})
	})
}

func (p *Panel) RenderDialogs() {
	// Plugin import security report + install confirm.
	ui.Dialog(p.app.ImportOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(480), s.MaxHeight(520), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text(p.app.ImportTitle).Style(s.FontWeight(s.Bold))
			ui.Dynamic(func() {
				switch p.app.ImportLevel.Get() {
				case "fail":
					ui.Badge(locales.ScanFail()).Style(s.TextColor(s.Palette.Danger))
				case "warn":
					ui.Badge(locales.ScanWarn()).Style(s.TextColor(s.Palette.Warning))
				default:
					ui.Badge(locales.ScanPass()).Style(s.TextColor(s.Palette.Success))
				}
			})
			ui.Text(p.app.ImportError).Style(s.TextColor(s.Palette.Danger))
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(280), s.MinHeight(120)).Children(func() {
				ui.Dynamic(func() {
					lines := p.app.ImportLines.Get()
					if len(lines) == 0 {
						ui.Text("—").Style(muted)
						return
					}
					for _, line := range lines {
						line := line
						ui.Text(line).Style(s.FontSize(12))
					}
				})
			})
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.ImportCancel()).OnClick(func() { p.app.ClosePluginImport(true) })
				ui.Dynamic(func() {
					canInstall := p.app.ImportLevel.Get() != "fail" && p.app.ImportPending != nil
					btn := ui.PrimaryButton(locales.InstallPlugin())
					if !canInstall {
						btn = btn.Disabled(true)
					}
					btn.OnClick(func() { p.app.ConfirmPluginImport() })
				})
			})
		})
	})

	// Plugin settings dialog — fields declared by the plugin via RPC.
	ui.Dialog(p.app.PlugOpen, func(panel ui.Element) {
		ui.Column().Style(s.Width(420), s.Padding(16), s.Gap(10)).Children(func() {
			ui.Text(p.app.PlugTitle).Style(s.FontWeight(s.Bold))
			ui.Text(p.app.PlugError).Style(s.TextColor(s.Palette.Danger))
			ui.Dynamic(func() {
				fields := p.app.PlugFields.Get()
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
				ui.Button(locales.Cancel()).OnClick(func() { p.app.ClosePluginSettings() })
				ui.PrimaryButton(locales.Save()).OnClick(func() { p.app.SavePluginSettings() })
			})
		})
	})
}
