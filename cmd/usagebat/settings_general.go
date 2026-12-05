package main

import (
	"fmt"
	"strconv"

	"github.com/yutat23/usagebat/internal/autostart"
	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/tray"
	"github.com/yutat23/usagebat/internal/webui"
)

// generalSections is the General tab: one section per service in the user's
// order, then how the icon looks, how often it refreshes, the language and the
// app itself.
func (a *app) generalSections(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, f fields) []webui.Section {
	var out []webui.Section
	order := cfg.Services()
	collecting := 0
	for _, family := range order {
		if cfg.Collecting(family) {
			collecting++
		}
	}
	shownFamilies := map[string]bool{}
	for _, id := range cfg.EnabledDisplaySources() {
		if family := sourceFamily(id); cfg.Collecting(family) {
			shownFamilies[family] = true
		}
	}
	for i, family := range order {
		out = append(out, a.serviceSection(cfg, snap, p, family, serviceRules{
			first: i == 0, last: i == len(order)-1,
			onlyCollected: collecting == 1 && cfg.Collecting(family),
			onlyShown:     len(shownFamilies) == 1 && shownFamilies[family],
		}))
	}

	editable := cfg.EditableSettings()
	icon := webui.Section{Title: p.T("iconStyle")}
	mode := cfg.Mode()
	for _, m := range []config.DisplayMode{config.ModeBoth, config.ModeBattery, config.ModePercent} {
		icon.Rows = append(icon.Rows, webui.Row{
			ID: idModePfx + string(m), Label: modeTitle(m, p),
			Kind: webui.KindRadio, Group: "mode", Checked: mode == m,
		})
	}
	// The layout only means something to the square Windows icon; the macOS
	// menu bar has room for every bar.
	if a.backend != nil && a.backend.Layout() == tray.LayoutSquare {
		layout := f.selectRow("icon.windowsLayout", p.T("windowsLayout"), editable.Icon.WindowsLayout,
			[]webui.Option{{Value: "stack", Label: p.T("layoutStack")},
				{Value: "single", Label: p.T("layoutSingle")}})
		layout.Detail = p.T("windowsLayoutDetail")
		icon.Rows = append(icon.Rows, layout)
	}
	// The menu bar icon is drawn at whatever size is asked for; the square
	// tray icon is sized by Windows.
	if a.backend != nil && a.backend.Layout() == tray.LayoutStrip {
		var options []webui.Option
		for _, size := range []struct{ value, label string }{
			{"1", "iconSizeSmall"}, {"1.2", "iconSizeStandard"}, {"1.4", "iconSizeLarge"}, {"1.6", "iconSizeLarger"},
		} {
			options = append(options, webui.Option{Value: size.value, Label: p.T(size.label)})
		}
		icon.Rows = append(icon.Rows, f.selectRow("icon.dotSize", p.T("iconSize"),
			strconv.FormatFloat(editable.Icon.DotSize, 'f', -1, 64), options))
	}
	out = append(out, icon)

	out = append(out, webui.Section{Title: p.T("refreshSettings"), Rows: []webui.Row{
		f.input("refreshSeconds", p.T("refreshInterval"), strconv.Itoa(editable.RefreshSeconds),
			"number", "5", "3600", p.T("secondsDetail")),
		{ID: idRefresh, Label: p.T("refreshNow"), Kind: webui.KindAction,
			Done: p.T("refreshed"), Heavy: true},
	}})

	language := webui.Section{Title: p.T("language")}
	current := cfg.LanguageSetting()
	for _, choice := range []struct{ id, title string }{
		{i18n.Auto, p.T("systemDefault")}, {i18n.EN, p.T("english")}, {i18n.JA, p.T("japanese")},
	} {
		language.Rows = append(language.Rows, webui.Row{
			ID: idLanguagePfx + choice.id, Label: choice.title,
			Kind: webui.KindRadio, Group: "language", Checked: current == choice.id, Heavy: true,
		})
	}
	out = append(out, language)

	app := webui.Section{Title: p.T("appSettings")}
	if autostart.Supported() {
		enabled, err := autostart.Enabled()
		row := webui.Row{
			ID: idAutostart, Label: p.T("launchAtStartup"),
			Kind: webui.KindToggle, Checked: enabled,
		}
		if err != nil {
			row.Detail = err.Error()
		}
		app.Rows = append(app.Rows, row)
	}
	app.Rows = append(app.Rows, webui.Row{
		ID: idConfig, Label: p.T("openConfig"), Kind: webui.KindAction,
		Detail: cfg.FilePath(), Done: p.T("opened"),
	})
	out = append(out, app)
	return out
}

// serviceRules are what a service's section needs to know about the others.
type serviceRules struct {
	first, last bool
	// onlyCollected: this is the last service being read, so it cannot be
	// switched off.
	onlyCollected bool
	// onlyShown: this is the last service in the icon.
	onlyShown bool
}

// serviceSection gathers everything about one service: whether it is read,
// whether and which of its accounts the icon draws, which periods, and where
// it sits in the order.
func (a *app) serviceSection(cfg *config.Config, snap *model.Snapshot, p i18n.Printer,
	family string, rules serviceRules) webui.Section {
	section := webui.Section{Title: serviceName(family)}
	collect := cfg.Collecting(family)

	if !a.isAvailable(family) {
		section.Rows = append(section.Rows, webui.Row{
			Kind: webui.KindStatus, Warn: collect,
			Label: p.T("serviceNotFound"), Detail: p.T("serviceNotFound." + family),
		})
	}
	row := webui.Row{
		ID: idCollectPfx + family, Label: p.T("collectService"),
		Kind: webui.KindToggle, Checked: collect, Heavy: true,
	}
	if rules.onlyCollected {
		row.Disabled, row.Detail = true, p.T("problem.lastCollector")
	}
	section.Rows = append(section.Rows, row)

	if collect {
		accounts := accountIDs(snap, family)
		shown := cfg.DisplayedAccounts(family, accounts)
		any := false
		for _, id := range cfg.EnabledDisplaySources() {
			any = any || sourceFamily(id) == family
		}
		row := webui.Row{
			ID: idSourcePfx + family, Label: p.T("showInIcon"),
			Kind: webui.KindToggle, Checked: any,
		}
		if any && rules.onlyShown {
			row.Disabled, row.Detail = true, p.T("problem.lastSource")
		}
		section.Rows = append(section.Rows, row)
		if any && len(accounts) > 1 {
			for _, id := range accounts {
				src, _ := findSource(snap, id)
				section.Rows = append(section.Rows, webui.Row{
					ID: idSourcePfx + id, Label: src.Name,
					Kind: webui.KindToggle, Checked: shown[id], Indent: 1,
				})
			}
		}
		if any {
			section.Rows = append(section.Rows, periodRows(cfg, snap, p, family)...)
		}
	}

	if !rules.first {
		section.Rows = append(section.Rows, webui.Row{
			ID: idServiceMovePfx + family + ":up", Label: p.T("moveServiceUp"),
			Kind: webui.KindAction, Done: p.T("moved"), Heavy: true,
		})
	}
	if !rules.last {
		section.Rows = append(section.Rows, webui.Row{
			ID: idServiceMovePfx + family + ":down", Label: p.T("moveServiceDown"),
			Kind: webui.KindAction, Done: p.T("moved"), Heavy: true,
		})
	}
	return section
}

// periodRows choose which of a service's periods the icon draws: the
// shortest one it reports, or the ones picked by hand.
func periodRows(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, family string) []webui.Row {
	auto, windows := cfg.LimitSelection(family)
	group := "limit-" + family
	autoRow := webui.Row{
		ID: idLimitPfx + family + ":auto", Label: p.T("periodsAuto"),
		Kind: webui.KindRadio, Group: group, Checked: auto,
	}
	reported := reportedWindows(snap, family)
	for _, w := range model.AllWindows {
		if reported[w] {
			autoRow.Detail = fmt.Sprintf(p.T("periodsAutoNow"), p.WindowTitle(w))
			break
		}
	}
	rows := []webui.Row{autoRow, {
		ID: idLimitPfx + family + ":manual", Label: p.T("periodsManual"),
		Kind: webui.KindRadio, Group: group, Checked: !auto,
	}}

	selected := map[model.Window]bool{}
	for _, w := range windows {
		selected[w] = true
	}
	for _, w := range model.AllWindows {
		// A period the service has never reported would draw an empty bar,
		// so it is offered only if it is already selected or nothing is known.
		if len(reported) > 0 && !reported[w] && !selected[w] {
			continue
		}
		row := webui.Row{
			ID: idLimitPfx + family + ":" + string(w), Label: p.WindowTitle(w),
			Kind: webui.KindToggle, Checked: !auto && selected[w], Indent: 1,
			Disabled: auto,
		}
		if !auto && selected[w] && len(windows) == 1 {
			row.Disabled, row.Detail = true, p.T("problem.lastWindow")
		}
		rows = append(rows, row)
	}
	return rows
}

// reportedWindows are the periods any account of a service has a reading for.
func reportedWindows(snap *model.Snapshot, family string) map[model.Window]bool {
	out := map[model.Window]bool{}
	for _, src := range snap.Sources {
		if sourceFamily(src.ID) != family {
			continue
		}
		for w, st := range src.Windows {
			if st.Known {
				out[w] = true
			}
		}
	}
	return out
}

// refreshedAt says when the figures on screen were collected.
func refreshedAt(snap *model.Snapshot, p i18n.Printer) string {
	if snap == nil || snap.UpdatedAt.IsZero() {
		return ""
	}
	return fmt.Sprintf(p.T("lastRefreshed"), snap.UpdatedAt.Local().Format("15:04:05"))
}
