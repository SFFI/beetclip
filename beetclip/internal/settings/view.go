package settings

import (
	"context"
	"log"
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

func pluginLabelFor(name string) string {
	switch name {
	case "local":
		return locales.LocalFTS()
	case "meilisearch":
		return "Meilisearch"
	case "redis":
		return locales.RedisCache()
	default:
		return name
	}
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

				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.HistoryLimit()).Style(muted)
					ui.TextInput(p.app.LimitStr).Style(s.Width(160), s.MaxWidth(s.Fill))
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

				ui.Text(locales.SearchBackend()).Style(s.FontWeight(s.Bold))
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(locales.Current()).Style(s.Width(80))
					ui.Text(p.app.BackendName).Style(s.Width(s.Fill), s.MaxWidth(s.Fill))
				})
				ui.Text(locales.PluginConnHint()).Style(muted)

				pluginRow := func(label, name string) {
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 0)).Children(func() {
						ui.Text(label).Style(s.Width(120), s.MaxWidth(s.Fill))
						ui.Dynamic(func() {
							running := p.app.ActivePlug.Get() == name
							if running {
								ui.Badge(locales.Running()).Style(s.TextColor(s.Palette.Success))
								if name == "local" {
									ui.Button(locales.InUse()).Disabled(true).Style(s.Width(72))
								} else {
									ui.Button(locales.Restart()).Style(s.Width(72)).OnClick(func() {
										p.app.ActivateBackendForce(name, true)
									})
								}
							} else {
								ui.Button(locales.Enable()).Style(s.Width(72)).OnClick(func() {
									p.app.ActivateBackend(name)
									if p.app.PluginsOpen != nil {
										p.app.PluginsOpen.Set(false)
									}
								})
							}
							ui.Button(locales.SettingsAction()).Style(s.Width(88)).OnClick(func() { p.app.OpenPluginSettings(name) })
						})
					})
				}

				// Only the active backend is always visible; the rest hide
				// behind a collapsible until the user wants to switch.
				ui.Dynamic(func() {
					cur := p.app.ActivePlug.Get()
					if cur == "" {
						cur = "local"
					}
					pluginRow(pluginLabelFor(cur), cur)
				})
				ui.Collapsible(locales.OtherPlugins(), p.app.PluginsOpen, func() {
					ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
						pluginRow(locales.LocalFTS(), "local")
						pluginRow("Meilisearch", "meilisearch")
						pluginRow(locales.RedisCache(), "redis")
						// Imported third-party plugins.
						ui.Dynamic(func() {
							for _, ip := range p.app.ListImportedPlugins() {
								ip := ip
								label := ip.Name
								if label == "" {
									label = ip.ID
								}
								label += " " + ip.Version
								// Avoid duplicate rows for built-ins already listed.
								if ip.ID == "meilisearch" || ip.ID == "redis" || ip.ID == "local" {
									continue
								}
								pluginRow(label, ip.ID)
								ui.Row().Style(s.Width(s.Fill), s.Justify(s.End)).Children(func() {
									ui.Button(locales.UninstallPlugin()).Style(s.MinWidth(88)).OnClick(func() {
										go func() {
											if err := p.app.UninstallImportedPlugin(ip.ID); err != nil {
												p.app.SetStatus(err.Error())
											}
										}()
									})
								})
							}
						})
					})
				})

				// Plugin center: import zip + developer docs (local first phase).
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true), s.MarginTop(8)).Children(func() {
					ui.PrimaryButton(locales.ImportPlugin()).Style(s.MinWidth(140)).OnClick(func() {
						p.app.BeginPluginImport()
					})
					ui.Button(locales.PluginDocs()).Style(s.MinWidth(120)).OnClick(func() {
						p.app.OpenPluginDocs()
					})
				})
				ui.Text(locales.ImportPluginHint()).Style(muted)

				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
					ui.PrimaryButton(locales.SaveGeneral()).OnClick(func() { p.app.ApplySettings() })
					ui.Button(locales.TestConnection()).OnClick(func() {
						p.app.ActivateBackend(strings.TrimSpace(p.app.BackendName.Get()))
						h := p.app.RT.Health(context.Background())
						if h.OK {
							p.app.SetStatus(locales.ConnOk(p.app.BackendName.Get()))
						} else {
							p.app.SetStatus(locales.ConnFail(h.Detail))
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
