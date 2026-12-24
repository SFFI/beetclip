package plugs

import (
	"context"
	"strings"

	"github.com/beetclip/beetclip/internal/appcore"
	"github.com/beetclip/beetclip/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Panel renders the plugins page.
type Panel struct {
	app *appcore.App
}

var muted = s.TextColor(s.Palette.TextMuted)

// NewPanel creates the plugins panel.
func NewPanel(a *appcore.App) *Panel { return &Panel{app: a} }

// hrow: horizontal layout without ui.Row (TabPanels dispose crash on beta.15).
func hrow(styles ...s.Attr) ui.Element {
	base := []s.Attr{s.Width(s.Fill), s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8)}
	base = append(base, styles...)
	return ui.Column().Style(base...)
}

func (p *Panel) View() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Gap(8)).Children(func() {
		ui.Text(locales.SearchBackend()).Style(s.FontWeight(s.Bold))
		hrow().Children(func() {
			ui.Text(locales.Current()).Style(s.Width(80))
			ui.Text(p.app.BackendName).Style(s.Width(s.Fill), s.MaxWidth(s.Fill))
		})
		ui.Text(locales.PluginConnHint()).Style(muted)

		ui.Text(locales.OtherPlugins()).Style(s.FontWeight(s.Bold))
		// Static rows: no nested Dynamic inside TabPanels.
		for _, name := range []string{"local", "meilisearch", "redis"} {
			name := name
			label := name
			switch name {
			case "local":
				label = locales.LocalFTS()
			case "redis":
				label = locales.RedisCache()
			case "meilisearch":
				label = "Meilisearch"
			}
			pluginLabel := label
			hrow(s.Padding(6, 0)).Children(func() {
				ui.Text(pluginLabel).Style(s.Width(120), s.MaxWidth(s.Fill))
				ui.Button(locales.Enable()).Style(s.Width(72)).OnClick(func() {
					p.app.ActivateBackend(name)
				})
				ui.Button(locales.SettingsAction()).Style(s.Width(88)).OnClick(func() {
					p.app.OpenPluginSettings(name)
				})
			})
		}

		// Imported plugins (static list).
		for _, ip := range p.app.ListImportedPlugins() {
			ip := ip
			if ip.ID == "meilisearch" || ip.ID == "redis" || ip.ID == "local" {
				continue
			}
			label := ip.Name
			if label == "" {
				label = ip.ID
			}
			label += " " + ip.Version
			importLabel := label
			importID := ip.ID
			hrow(s.Padding(6, 0)).Children(func() {
				ui.Text(importLabel).Style(s.Width(120), s.MaxWidth(s.Fill))
				ui.Button(locales.SettingsAction()).Style(s.Width(88)).OnClick(func() {
					p.app.OpenPluginSettings(importID)
				})
				ui.Button(locales.UninstallPlugin()).Style(s.MinWidth(88)).OnClick(func() {
					if err := p.app.UninstallImportedPlugin(importID); err != nil {
						p.app.SetStatus(err.Error())
					}
				})
			})
		}

		hrow(s.MarginTop(8), s.Wrap(true)).Children(func() {
			ui.PrimaryButton(locales.ImportPlugin()).Style(s.MinWidth(140)).OnClick(func() {
				p.app.BeginPluginImport()
			})
			ui.Button(locales.PluginDocs()).Style(s.MinWidth(120)).OnClick(func() {
				p.app.OpenPluginDocs()
			})
		})
		ui.Text(locales.ImportPluginHint()).Style(muted)
	})
	_ = context.Background
	_ = strings.TrimSpace
}
