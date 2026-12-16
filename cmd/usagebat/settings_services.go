package main

import (
	"fmt"
	"strings"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/provider/codex"
	"github.com/yutat23/usagebat/internal/webui"
)

// serviceSections is one service's panel: whether it is read and how that is
// going, what the icon shows of it, its accounts, and how it is reached.
func (a *app) serviceSections(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, f fields, family string) []webui.Section {
	editable := cfg.EditableSettings()
	collect := cfg.Collecting(family)

	state := webui.Section{}
	state.Rows = append(state.Rows, a.serviceStatus(family, collect, snap, p))
	row := webui.Row{
		ID: idCollectPfx + family, Label: p.T("collectService"), Detail: p.T("collectServiceDetail"),
		Kind: webui.KindToggle, Checked: collect, Heavy: true,
	}
	if collect && onlyCollected(cfg, family) {
		row.Disabled, row.Detail = true, p.T("problem.lastCollector")
	}
	state.Rows = append(state.Rows, row)
	out := []webui.Section{state}

	if collect {
		out = append(out, iconSection(cfg, snap, p, family))
	}
	if family == model.SourceCodex {
		sec := webui.Section{Title: p.T("switcherTitle")}
		sec.Rows = append(sec.Rows, segment(p.T("switcherMode"), p.T("switcherDetail"), []webui.Option{
			{Value: settingChoice("codex.switcher", "false"), Label: p.T("switcherOff"), Checked: !editable.CodexSwitcher},
			{Value: settingChoice("codex.switcher", "true"), Label: p.T("switcherOn"), Checked: editable.CodexSwitcher},
		}))
		if editable.CodexSwitcher {
			for _, src := range snap.Sources {
				if strings.HasPrefix(src.ID, "codex:sw-") && !src.Pending {
					detail := p.T("switcherAlias")
					if src.Switcher != "" {
						detail += " · " + p.T("switcher."+src.Switcher)
					}
					sec.Rows = append(sec.Rows, f.input("codex.switcherLabels."+src.ID, src.Short, src.Name, "text", "", "", detail))
				}
			}
		}
		out = append(out, sec)
	}
	if kind, ok := profileKinds(editable, p)[family]; ok {
		out = append(out, profileSections(kind, snap, p, f)...)
	}
	return append(out, connectionSection(family, editable, p, f))
}

// onlyCollected reports whether family is the last service being read, which
// cannot be switched off.
func onlyCollected(cfg *config.Config, family string) bool {
	n := 0
	for _, other := range cfg.Services() {
		if cfg.Collecting(other) {
			n++
		}
	}
	return n == 1 && cfg.Collecting(family)
}

// serviceStatus is the first line of a service's panel: found or not, and
// whether its last reading worked.
func (a *app) serviceStatus(family string, collect bool, snap *model.Snapshot, p i18n.Printer) webui.Row {
	if !a.isAvailable(family) {
		return webui.Row{Kind: webui.KindStatus, Warn: collect,
			Label: p.T("serviceNotFound"), Detail: p.T("serviceNotFound." + family)}
	}
	if !collect {
		return webui.Row{Kind: webui.KindStatus, Label: p.T("serviceFound"), Detail: p.T("serviceOffDetail")}
	}
	for _, src := range snap.Sources {
		if sourceFamily(src.ID) != family || src.Err == "" {
			continue
		}
		row := webui.Row{Kind: webui.KindStatus, Warn: true, Label: p.T("healthError"), Detail: src.Name + ": " + src.Err}
		if needsSignIn(src.Err) {
			row.Lines = []string{p.T("serviceNotFound." + family)}
		}
		return row
	}
	return webui.Row{Kind: webui.KindStatus, Label: p.T("accountReading"), Detail: refreshedAt(snap, p)}
}

// iconSection says whether the icon draws this service, which of its
// accounts, and which periods.
func iconSection(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, family string) webui.Section {
	section := webui.Section{Title: p.T("inTheIcon")}
	accounts := accountIDs(snap, family)
	shown := cfg.DisplayedAccounts(family, accounts)
	any := shownFamilies(cfg)[family]
	row := webui.Row{ID: idSourcePfx + family, Label: p.T("showInIcon"), Kind: webui.KindToggle, Checked: any}
	if any && len(shownFamilies(cfg)) == 1 {
		row.Disabled, row.Detail = true, p.T("problem.lastSource")
	}
	section.Rows = append(section.Rows, row)
	if !any {
		return section
	}
	if len(accounts) > 1 {
		for _, id := range accounts {
			src, _ := findSource(snap, id)
			section.Rows = append(section.Rows, webui.Row{
				ID: idSourcePfx + id, Label: src.Name, Kind: webui.KindToggle, Checked: shown[id], Indent: 1,
			})
		}
	}
	section.Rows = append(section.Rows, periodRows(cfg, snap, p, family)...)
	return section
}

// periodRows choose which of a service's periods the icon draws: the
// shortest one it reports, or the ones picked by hand.
func periodRows(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, family string) []webui.Row {
	auto, windows := cfg.LimitSelection(family)
	reported := reportedWindows(snap, family)
	detail := ""
	if auto {
		for _, w := range model.AllWindows {
			if reported[w] {
				detail = fmt.Sprintf(p.T("periodsAutoNow"), p.WindowTitle(w))
				break
			}
		}
	}
	rows := []webui.Row{segment(p.T("periods"), detail, []webui.Option{
		{Value: idLimitPfx + family + ":auto", Label: p.T("periodsAuto"), Checked: auto},
		{Value: idLimitPfx + family + ":manual", Label: p.T("periodsManual"), Checked: !auto},
	})}
	if auto {
		return rows
	}

	selected := map[model.Window]bool{}
	for _, w := range windows {
		selected[w] = true
	}
	chips := webui.Row{Kind: webui.KindChips, Label: p.T("periodsShown"), Indent: 1}
	if len(windows) == 1 {
		chips.Detail = p.T("problem.lastWindow")
	}
	for _, w := range model.AllWindows {
		// A period the service has never reported would draw an empty bar,
		// so it is offered only if it is already selected or nothing is known.
		if len(reported) > 0 && !reported[w] && !selected[w] {
			continue
		}
		chips.Options = append(chips.Options, webui.Option{
			Value: idLimitPfx + family + ":" + string(w), Label: p.WindowTitle(w),
			Checked: selected[w], Disabled: selected[w] && len(windows) == 1,
		})
	}
	return append(rows, chips)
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

// profileSections are a card per account, with its order and removal beside
// its name, then a card for adding another.
func profileSections(kind profileKind, snap *model.Snapshot, p i18n.Printer, f fields) []webui.Section {
	var out []webui.Section
	n := len(kind.profiles)
	for index, profile := range kind.profiles {
		name := profileName(kind, profile, index, snap)
		section := webui.Section{Title: name}
		standard := kind.switcher && codex.SwitcherHome(kind.resolve(profile)) != ""
		if standard {
			section.Rows = append(section.Rows, webui.Row{Kind: webui.KindStatus, Label: p.T("switcherHome")})
		} else {
			section.Rows = append(section.Rows, profileStatus(kind, profile, snap, p))
		}
		prefix := fmt.Sprintf("%s.profiles.%d.", kind.settingPrefix, index)
		section.Rows = append(section.Rows,
			f.input(prefix+"path", p.T("profilePath"), profile.Path, "text", "", "", kind.pathDetail),
		)
		if !standard {
			section.Rows = append(section.Rows,
				f.input(prefix+"label", p.T("profileLabel"), profile.Label, "text", "", "", p.T("profileLabelDetail")),
				f.input(prefix+"short", p.T("profileShort"), profile.Short, "text", "", "", p.T("profileShortDetail")),
			)
		}
		if n > 1 {
			section.Tools = []webui.Row{{
				Kind: webui.KindButtons, Label: name, Heavy: true,
				Options: []webui.Option{
					{Value: fmt.Sprintf("%s:move:%d:up", kind.actionID, index), Label: "↑", Disabled: index == 0,
						Done: p.T("moved"), AriaLabel: fmt.Sprintf(p.T("moveEarlier"), name)},
					{Value: fmt.Sprintf("%s:move:%d:down", kind.actionID, index), Label: "↓", Disabled: index == n-1,
						Done: p.T("moved"), AriaLabel: fmt.Sprintf(p.T("moveLater"), name)},
					{Value: fmt.Sprintf("%s:remove:%d", kind.actionID, index), Label: p.T("remove"), Danger: true,
						Confirm: fmt.Sprintf(p.T("confirmRemoveAccount"), name), Done: p.T("removed")},
				},
			}}
		}
		out = append(out, section)
	}

	add := webui.Section{Title: p.T("addAccount")}
	configured := map[string]bool{}
	for _, profile := range kind.profiles {
		configured[kind.resolve(profile)] = true
	}
	detected := webui.Row{Kind: webui.KindButtons, Label: p.T("detected"), Detail: p.T("detectedDetail"),
		Heavy: true, Done: p.T("added")}
	for _, candidate := range kind.candidates {
		if configured[kind.resolve(config.Profile{Path: candidate})] {
			continue
		}
		detected.Options = append(detected.Options, webui.Option{
			Value: kind.actionID + addPathSuffix + candidate, Label: "+ " + candidate,
			AriaLabel: fmt.Sprintf(p.T("addDetected"), candidate),
		})
	}
	if len(detected.Options) > 0 {
		add.Rows = append(add.Rows, detected)
	}
	byPath := f.input("", p.T("addByPath"), "", "text", "", "", p.T("addByPathDetail"))
	byPath.ID = kind.actionID + ":add"
	byPath.Placeholder = fmt.Sprintf(p.T("examplePlaceholder"), kind.example)
	byPath.Button, byPath.Done, byPath.Heavy = p.T("add"), p.T("added"), true
	add.Rows = append(add.Rows, byPath)
	return append(out, add)
}

// connectionSection is how usagebat reaches one service.
func connectionSection(family string, editable config.Editable, p i18n.Printer, f fields) webui.Section {
	section := webui.Section{Title: p.T("connection")}
	timeout := func(key string, value int) webui.Row {
		return f.number(key, p.T("timeout"), value, 5, 300, p.T("unitSeconds"), "")
	}
	cliPath := func(key, value string) webui.Row {
		row := f.input(key, p.T("cliPath"), value, "text", "", "", p.T("cliPathDetail"))
		row.Placeholder = p.T("autoDetect")
		return row
	}
	switch family {
	case model.SourceClaudeCode:
		section.Rows = append(section.Rows,
			cliPath("claude.cliPath", editable.ClaudeCLIPath), timeout("claude.timeoutSeconds", editable.ClaudeTimeout))
	case model.SourceCodex:
		section.Rows = append(section.Rows,
			cliPath("codex.cliPath", editable.CodexCLIPath), timeout("codex.timeoutSeconds", editable.CodexTimeout))
	case model.SourceCursor:
		// Only whether a key is configured: a token belongs in the config
		// file, not in a field on a local web server.
		key := webui.Row{Kind: webui.KindStatus, Label: p.T("cursorAPIKeyUnset"), Detail: p.T("cursorAPIKeyDetail")}
		if editable.CursorAPIKeySet {
			key.Label = p.T("cursorAPIKeySet")
		}
		section.Rows = append(section.Rows, key, timeout("cursor.timeoutSeconds", editable.CursorTimeout))
	}
	return section
}
