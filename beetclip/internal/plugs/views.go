package plugs

import (
	"context"
	"strings"

	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panel renders the settings page and plugin settings dialog.
type Panel struct {
	app *appcore.App
}

var muted = s.TextColor(s.Palette.TextMuted)

// NewPanel creates the settings panel.
func NewPanel(a *appcore.App) *Panel { return &Panel{app: a} }

func (p *Panel) View() {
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
					// 测试链接
					ui.Button(locales.TestConnection()).OnClick(func() {
						p.app.ActivateBackend(strings.TrimSpace(p.app.BackendName.Get()))
						h := p.app.RT.Health(context.Background())
						if h.OK {
							p.app.SetStatus(locales.ConnOk(p.app.BackendName.Get()))
						} else {
							p.app.SetStatus(locales.ConnFail(h.Detail))
						}
					})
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
		})
	})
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
