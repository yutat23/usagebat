package main

import (
	"fmt"
	"strconv"

	"github.com/yutat23/usagebat/internal/autostart"
	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/render"
	"github.com/yutat23/usagebat/internal/webui"
)

// segment is a row choosing one of a few options, each posting its own id.
func segment(label, detail string, options []webui.Option) webui.Row {
	return webui.Row{Kind: webui.KindSegment, Label: label, Detail: detail, Options: options}
}

// settingChoice is the id of a segment option that sets key to value.
func settingChoice(key, value string) string { return "setting:" + key + "=" + value }

// iconSections is the Icon panel: what the icon looks like and the order of
// the services in it.
func (a *app) iconSections(cfg *config.Config, design iconDesign, cells []render.Cell, p i18n.Printer) []webui.Section {
	samples := design.samples()
	preview := design.previewSection(cells, p)
	style := webui.Section{Title: p.T("menuBarDesign")}
	if design.key != config.MacStyleKey {
		style.Title = p.T("trayDesign")
		layout := design.geometry.WindowsLayout
		style.Rows = append(style.Rows, segment(p.T("windowsLayout"), p.T("windowsLayoutDetail"), []webui.Option{
			{Value: settingChoice("icon.windowsLayout", "stack"), Label: p.T("layoutStack"), Checked: layout == "stack"},
			{Value: settingChoice("icon.windowsLayout", "single"), Label: p.T("layoutSingle"), Checked: layout == "single"},
		}))
	}
	if design.key == config.WindowsStackStyleKey {
		style.Note = p.T("stackHint")
	} else {
		var modes []webui.Option
		for _, m := range []config.DisplayMode{config.ModeBoth, config.ModeBattery, config.ModePercent} {
			modes = append(modes, webui.Option{Value: idModePfx + string(m), Label: modeTitle(m, p), Checked: design.mode == m})
		}
		style.Rows = append(style.Rows, segment(p.T("iconShows"), "", modes))
	}
	if design.key == config.MacStyleKey {
		samples = samples[:2]
	}
	var styles []webui.Option
	for _, name := range config.IconStyles(design.key, design.mode) {
		example := design
		example.style = name
		styles = append(styles, webui.Option{
			Value: settingChoice(design.key, name), Label: p.T("design." + name), Checked: design.style == name,
			Image: example.previewIcon(samples, false, 2), DarkImage: example.previewIcon(samples, true, 2),
		})
	}
	style.Rows = append(style.Rows, segment(p.T("iconStyle"), "", styles))
	if a.backend != nil && design.key == config.MacStyleKey {
		current := strconv.FormatFloat(design.geometry.DotSize, 'f', -1, 64)
		var sizes []webui.Option
		for _, size := range []struct{ value, label string }{
			{"1", "iconSizeSmall"}, {"1.2", "iconSizeStandard"}, {"1.4", "iconSizeLarge"}, {"1.6", "iconSizeLarger"},
		} {
			sizes = append(sizes, webui.Option{Value: settingChoice("icon.dotSize", size.value),
				Label: p.T(size.label), Checked: current == size.value})
		}
		style.Rows = append(style.Rows, segment(p.T("iconSize"), "", sizes))
	}

	prefs := cfg.Preferences()
	var themes []webui.Option
	for _, item := range []struct{ id, label string }{{"pixel", "Classic Pixel"}, {"minimal", "Minimal"}, {"compact", "Compact"}, {"lcd", "Retro LCD"}} {
		themes = append(themes, webui.Option{Value: settingChoice("planner.theme", item.id), Label: item.label, Checked: prefs.Theme == item.id})
	}
	popup := webui.Section{Title: p.T("popupAndDashboard"), Rows: []webui.Row{
		segment(p.T("popup"), p.T("popupLayoutHint"), []webui.Option{
			{Value: settingChoice("planner.compareAccounts", "false"), Label: p.T("popupFocus"), Checked: !prefs.CompareAccounts},
			{Value: settingChoice("planner.compareAccounts", "true"), Label: p.T("popupCompare"), Checked: prefs.CompareAccounts},
		}),
		segment(p.T("theme"), "", themes),
	}}

	order := webui.Section{Title: p.T("serviceOrder"), Note: p.T("serviceOrderNote")}
	services := cfg.Services()
	shown := shownFamilies(cfg)
	for i, family := range services {
		state := p.T("orderHidden")
		switch {
		case !cfg.Collecting(family):
			state = p.T("healthOff")
		case shown[family]:
			state = p.T("orderShown")
		}
		name := serviceName(family)
		order.Rows = append(order.Rows, webui.Row{
			Kind: webui.KindButtons, Label: fmt.Sprintf("%d. %s", i+1, name), Detail: state,
			Heavy: true, Done: p.T("moved"),
			Options: []webui.Option{
				{Value: idServiceMovePfx + family + ":up", Label: "↑", Disabled: i == 0,
					AriaLabel: fmt.Sprintf(p.T("moveEarlier"), name)},
				{Value: idServiceMovePfx + family + ":down", Label: "↓", Disabled: i == len(services)-1,
					AriaLabel: fmt.Sprintf(p.T("moveLater"), name)},
			},
		})
	}
	return []webui.Section{preview, style, popup, order}
}

// shownFamilies are the services the icon draws at least one account of.
func shownFamilies(cfg *config.Config) map[string]bool {
	out := map[string]bool{}
	for _, id := range cfg.EnabledDisplaySources() {
		if family := sourceFamily(id); cfg.Collecting(family) {
			out[family] = true
		}
	}
	return out
}

// generalSections is the General panel: language, startup, how often to
// refresh, updates and the config file.
func (a *app) generalSections(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, f fields) []webui.Section {
	editable := cfg.EditableSettings()

	app := webui.Section{Title: p.T("appSettings")}
	current := cfg.LanguageSetting()
	var languages []webui.Option
	for _, choice := range []struct{ id, title string }{
		{i18n.Auto, p.T("systemDefault")}, {i18n.EN, p.T("english")}, {i18n.JA, p.T("japanese")},
	} {
		languages = append(languages, webui.Option{Value: idLanguagePfx + choice.id, Label: choice.title, Checked: current == choice.id})
	}
	language := segment(p.T("language"), "", languages)
	language.Heavy = true
	app.Rows = append(app.Rows, language)
	if autostart.Supported() {
		enabled, err := autostart.Enabled()
		row := webui.Row{ID: idAutostart, Label: p.T("launchAtStartup"), Kind: webui.KindToggle, Checked: enabled}
		if err != nil {
			row.Detail = err.Error()
		}
		app.Rows = append(app.Rows, row)
	}

	refresh := webui.Section{Title: p.T("refreshSettings")}
	refresh.Rows = append(refresh.Rows,
		f.number("refreshSeconds", p.T("refreshInterval"), editable.RefreshSeconds, 5, 3600, p.T("unitSeconds"), ""),
		webui.Row{ID: idRefresh, Label: p.T("refreshNow"), Detail: refreshedAt(snap, p), Kind: webui.KindAction,
			Button: p.T("refreshButton"), Done: p.T("refreshed"), Heavy: true},
	)

	check := editable.UpdateCheck
	updates := webui.Section{Title: p.T("updateSettings")}
	updates.Rows = append(updates.Rows,
		webui.Row{ID: idUpdateCheck, Label: p.T("checkForUpdates"), Detail: p.T("updateDetail"),
			Kind: webui.KindToggle, Checked: check.Enabled},
	)
	// The interval is shown but locked while checking is off, so the switch
	// reads as the thing to change first.
	interval := f.number("updateCheck.intervalHours", p.T("updateInterval"), check.IntervalHours, 1, 168, p.T("unitHours"), "")
	interval.Disabled = !check.Enabled
	updates.Rows = append(updates.Rows, interval)
	if check.Enabled && a.updates != nil {
		updates.Rows = append(updates.Rows, a.updateRows(p)...)
	}

	files := webui.Section{Title: p.T("advanced")}
	files.Rows = append(files.Rows, webui.Row{
		ID: idConfig, Label: p.T("configFile"), Detail: tildePath(cfg.FilePath()),
		Kind: webui.KindAction, Button: p.T("open"), Done: p.T("opened"),
	})
	return []webui.Section{app, refresh, updates, files}
}

// previewSection shows the displayed limits, or labelled examples for the
// colour editor and when there is no reading to show.
func (d iconDesign) previewSection(cells []render.Cell, p i18n.Printer) webui.Section {
	section := webui.Section{Title: p.T("iconPreview")}
	if len(cells) == 0 {
		cells = d.samples()
		section.Title = p.T("iconSample")
	}
	for _, theme := range []struct {
		key  string
		dark bool
	}{{"light", false}, {"dark", true}} {
		if img := d.previewIcon(cells, theme.dark, 3); img != "" {
			section.Rows = append(section.Rows, webui.Row{
				Kind: webui.KindPreview, Image: img, Group: theme.key, Label: p.T(theme.key + "Theme"),
			})
		}
	}
	return section
}

// refreshedAt says when the figures on screen were collected.
func refreshedAt(snap *model.Snapshot, p i18n.Printer) string {
	if snap == nil || snap.UpdatedAt.IsZero() {
		return ""
	}
	return fmt.Sprintf(p.T("lastRefreshed"), snap.UpdatedAt.Local().Format("15:04:05"))
}
