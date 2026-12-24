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
// hrow avoids ui.Row: it panics on TabPanels dispose (mygo beta.15).
func hrow(styles ...s.Attr) func(func()) {
	base := []s.Attr{s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center)}
	base = append(base, styles...)
	return func(children func()) {
		ui.Column().Style(base...).Children(children)
	}
}

func (p *Panel) View() {
	// Header row is OUTSIDE ScrollView: a SpaceBetween Row as a direct child
	// of ScrollView crashes on TabPanels dispose (nil unsubscribe).
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(locales.General()).Style(s.FontWeight(s.Bold))
			ui.Text(versionLabel()).Style(muted)
		})

		ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.MinHeight(0),
			s.Shrink(1),
		).Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Gap(14),
				s.PaddingTop(4),
				s.PaddingBottom(48),
				s.PaddingLeft(16),
				s.PaddingRight(16),
			).Children(func() {
				// Language switcher — static buttons.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.Language()).Style(muted)
					ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						for _, tag := range []string{"zh-Hans", "en"} {
							tag := tag
							label := labelFor(tag)
							ui.Button(label).Style(s.MinWidth(110)).OnClick(func() {
								mygo.App.SetLocale(tag)
								p.app.SetStatus(locales.Language() + ": " + label)
							})
						}
						ui.Button(locales.ReloadLanguages()).Style(s.MinWidth(160)).OnClick(func() {
							p.app.ReloadLanguages()
						})
					})
				})

				// Theme selection lives in the header swatches; settings shows current name.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.Theme()).Style(muted)
					ui.Dynamic(func() {
						ui.Text(appcore.ThemeLabelFor(p.app.ThemeName.Get())).Style(s.FontWeight(s.Bold))
					})
					ui.Text(locales.ThemeHint()).Style(muted)
				})

				// Global hotkey recorder.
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

				// Login item.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.OpenAtLogin()).Style(muted)
					ui.Switch(p.app.OpenLogin, locales.OpenAtLogin()).OnChange(func() {
						v := p.app.OpenLogin.Get()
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
				})

				// History limit.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.HistoryLimit()).Style(muted)
					ui.TextInput(p.app.LimitStr).Style(s.Width(160), s.MaxWidth(s.Fill))
				})

				// Quote refresh interval.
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

				// Close-button behavior.
				ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
					ui.Text(locales.CloseAction()).Style(muted)
					opt := func(label, mode string) {
						btn := ui.Button(label).Style(s.MinWidth(120))
						btn = btn.Style(s.When(func() bool {
							return p.app.CloseAction.Get() == mode
						}, s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)))
						btn.OnClick(func() {
							p.app.CloseAction.Set(mode)
							_ = p.app.St.SetSetting(context.Background(), appcore.SettingCloseAction, mode)
							p.app.SetStatus(locales.SettingsSaved())
						})
					}
					ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
						opt(locales.CloseAsk(), appcore.CloseAsk)
						opt(locales.CloseTray(), appcore.CloseTray)
						opt(locales.CloseQuit(), appcore.CloseQuit)
					})
				})

				ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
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
			ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(8), s.Justify(s.End)).Children(func() {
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
					ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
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
			ui.Column().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.Cancel()).OnClick(func() { p.app.ClosePluginSettings() })
				ui.PrimaryButton(locales.Save()).OnClick(func() { p.app.SavePluginSettings() })
			})
		})
	})
}
