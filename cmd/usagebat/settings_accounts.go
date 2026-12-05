package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/provider/claudecode"
	"github.com/yutat23/usagebat/internal/provider/codex"
	"github.com/yutat23/usagebat/internal/webui"
)

// Account row identifiers. The Codex ones predate Claude profiles and keep
// their unprefixed names so the tray and older pages still match.
const (
	idCursorKeyClear = "cursor-apikey:clear"
	addPathSuffix    = ":add-path:"
)

// profileKind is what differs between Claude and Codex accounts.
type profileKind struct {
	family        string
	settingPrefix string // "claude" → setting:claude.profiles.N.path
	actionID      string // "claude-profile" → claude-profile:remove:N
	example       string
	accountTitle  string
	pathDetail    string
	profiles      []config.Profile
	candidates    []string
	// resolve is the directory a profile reads; id the source id its
	// readings carry ("" when it produces none).
	resolve func(config.Profile) string
	id      func(config.Profile) string
}

func profileKinds(editable config.Editable, p i18n.Printer) map[string]profileKind {
	return map[string]profileKind{
		model.SourceClaudeCode: {
			family: model.SourceClaudeCode, settingPrefix: "claude", actionID: "claude-profile",
			example: "~/.claude-work", accountTitle: p.T("claudeAccount"), pathDetail: p.T("claudeProfilePathDetail"),
			profiles: editable.ClaudeProfiles, candidates: claudecode.Candidates(),
			resolve: claudecode.ProfileDir, id: claudecode.ProfileID,
		},
		model.SourceCodex: {
			family: model.SourceCodex, settingPrefix: "codex", actionID: "profile",
			example: "~/.codex-work", accountTitle: p.T("codexAccount"), pathDetail: p.T("profilePathDetail"),
			profiles: editable.CodexProfiles, candidates: codex.Candidates(),
			resolve: codex.ProfileHome, id: codex.ProfileID,
		},
	}
}

// accountSections is the Accounts tab: each service's accounts and how it is
// reached, in the user's service order.
func (a *app) accountSections(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, f fields) []webui.Section {
	editable := cfg.EditableSettings()
	kinds := profileKinds(editable, p)
	var out []webui.Section
	for _, family := range cfg.Services() {
		if kind, ok := kinds[family]; ok {
			out = append(out, profileSections(kind, snap, p, f)...)
		}
		out = append(out, a.connectionSection(family, editable, p, f))
	}
	return out
}

func profileSections(kind profileKind, snap *model.Snapshot, p i18n.Printer, f fields) []webui.Section {
	var out []webui.Section
	n := len(kind.profiles)
	for index, profile := range kind.profiles {
		name := profileName(kind, profile, index, snap)
		section := webui.Section{Title: name}
		section.Rows = append(section.Rows, profileStatus(kind, profile, snap, p))
		prefix := fmt.Sprintf("%s.profiles.%d.", kind.settingPrefix, index)
		section.Rows = append(section.Rows,
			f.input(prefix+"path", p.T("profilePath"), profile.Path, "text", "", "", kind.pathDetail),
			f.input(prefix+"label", p.T("profileLabel"), profile.Label, "text", "", "", p.T("profileLabelDetail")),
			f.input(prefix+"short", p.T("profileShort"), profile.Short, "text", "", "", p.T("profileShortDetail")),
		)
		if n > 1 {
			if index > 0 {
				section.Rows = append(section.Rows, webui.Row{
					ID:    fmt.Sprintf("%s:move:%d:up", kind.actionID, index),
					Label: p.T("moveAccountUp"), Kind: webui.KindAction, Done: p.T("moved"), Heavy: true,
				})
			}
			if index < n-1 {
				section.Rows = append(section.Rows, webui.Row{
					ID:    fmt.Sprintf("%s:move:%d:down", kind.actionID, index),
					Label: p.T("moveAccountDown"), Kind: webui.KindAction, Done: p.T("moved"), Heavy: true,
				})
			}
			section.Rows = append(section.Rows, webui.Row{
				ID:    fmt.Sprintf("%s:remove:%d", kind.actionID, index),
				Label: p.T("removeAccount"), Kind: webui.KindAction, Heavy: true,
				Confirm: fmt.Sprintf(p.T("confirmRemoveAccount"), name), Done: p.T("removed"),
			})
		}
		out = append(out, section)
	}

	add := webui.Section{Title: fmt.Sprintf(p.T("addAccountTitle"), serviceName(kind.family))}
	configured := map[string]bool{}
	for _, profile := range kind.profiles {
		configured[kind.resolve(profile)] = true
	}
	for _, candidate := range kind.candidates {
		if configured[kind.resolve(config.Profile{Path: candidate})] {
			continue
		}
		add.Rows = append(add.Rows, webui.Row{
			ID: kind.actionID + addPathSuffix + candidate, Label: fmt.Sprintf(p.T("addDetected"), candidate),
			Kind: webui.KindAction, Done: p.T("added"), Heavy: true,
		})
	}
	byPath := f.input("", p.T("addByPath"), "", "text", "", "", p.T("addByPathDetail"))
	byPath.ID = kind.actionID + ":add"
	byPath.Placeholder = fmt.Sprintf(p.T("examplePlaceholder"), kind.example)
	byPath.SubmitLabel, byPath.Done, byPath.Heavy = p.T("add"), p.T("added"), true
	add.Rows = append(add.Rows, byPath)
	return append(out, add)
}

// profileName is what an account is called on its card: its label, else the
// name its readings carry, else its number.
func profileName(kind profileKind, profile config.Profile, index int, snap *model.Snapshot) string {
	if profile.Label != "" {
		return profile.Label
	}
	if src, ok := findSource(snap, kind.id(profile)); ok && src.Name != "" {
		return src.Name
	}
	return fmt.Sprintf("%s %d", kind.accountTitle, index+1)
}

// profileStatus says whether an account is being read and what it last said.
func profileStatus(kind profileKind, profile config.Profile, snap *model.Snapshot, p i18n.Printer) webui.Row {
	row := webui.Row{Kind: webui.KindStatus}
	dir := kind.resolve(profile)
	if err := checkProfileDir(kind.family, dir); err != nil {
		row.Warn, row.Label = true, p.Explain(err)
		return row
	}
	src, ok := findSource(snap, kind.id(profile))
	switch {
	case !ok:
		row.Label = p.T("accountNoReading")
	case src.Pending:
		row.Label = p.T("fetching")
	case src.Err != "":
		row.Warn, row.Label = true, src.Err
	default:
		row.Label = p.T("accountReading")
		for _, w := range model.AllWindows {
			if st, ok := src.Windows[w]; ok {
				row.Detail = statusLine(w, st, time.Now(), p)
				break
			}
		}
	}
	return row
}

// checkProfileDir is the disk-side check of an account directory.
func checkProfileDir(family, dir string) error {
	switch family {
	case model.SourceCodex:
		if !isDir(dir) {
			return config.Refuse(config.ProblemPathMissing)
		}
		if !codex.HasSessions(dir) {
			return config.Refuse(config.ProblemNoSessions)
		}
	case model.SourceClaudeCode:
		if !isDir(dir) {
			return config.Refuse(config.ProblemPathMissing)
		}
	}
	return nil
}

func isDir(path string) bool {
	fi, err := os.Stat(path)
	return path != "" && err == nil && fi.IsDir()
}

// checkNewProfilePath refuses a path that does not lead to a usable account
// directory, or that leads to one already listed (skip is the index being
// edited, or -1).
func checkNewProfilePath(kind profileKind, path string, skip int) error {
	path = strings.TrimSpace(path)
	if path == "" {
		return config.Refuse(config.ProblemPathEmpty)
	}
	dir := kind.resolve(config.Profile{Path: path})
	if err := checkProfileDir(kind.family, dir); err != nil {
		return err
	}
	for i, existing := range kind.profiles {
		if i != skip && kind.resolve(existing) == dir {
			return config.Refuse(config.ProblemDuplicateProfile)
		}
	}
	return nil
}

// applyAccountRow handles the Accounts tab's own rows. handled is false for
// anything else.
func (a *app) applyAccountRow(id, value string) (handled bool, err error) {
	cfg := a.currentConfig()
	kinds := profileKinds(cfg.EditableSettings(), i18n.New(cfg.LanguageSetting()))
	add := func(kind profileKind, path string) error {
		if err := checkNewProfilePath(kind, path, -1); err != nil {
			return err
		}
		return a.change(func(c *config.Config) error {
			if kind.family == model.SourceClaudeCode {
				return c.AddClaudeProfile(strings.TrimSpace(path))
			}
			return c.AddCodexProfile(strings.TrimSpace(path))
		})
	}
	for _, kind := range kinds {
		switch {
		case id == kind.actionID+":add":
			return true, add(kind, value)
		case strings.HasPrefix(id, kind.actionID+addPathSuffix):
			return true, add(kind, strings.TrimPrefix(id, kind.actionID+addPathSuffix))
		case strings.HasPrefix(id, "setting:"+kind.settingPrefix+".profiles.") && strings.HasSuffix(id, ".path"):
			index, err := strconv.Atoi(strings.TrimSuffix(
				strings.TrimPrefix(id, "setting:"+kind.settingPrefix+".profiles."), ".path"))
			if err != nil {
				return true, fmt.Errorf("invalid profile in %q", id)
			}
			if err := checkNewProfilePath(kind, value, index); err != nil {
				return true, err
			}
			return false, nil
		}
	}
	if id == idCursorKeyClear {
		return true, a.change(func(c *config.Config) error { return c.ClearCursorAPIKey() })
	}
	return false, nil
}

// connectionSection is how usagebat reaches one service.
func (a *app) connectionSection(family string, editable config.Editable, p i18n.Printer, f fields) webui.Section {
	section := webui.Section{Title: fmt.Sprintf(p.T("connectionTitle"), serviceName(family))}
	found := webui.Row{Kind: webui.KindStatus, Label: p.T("serviceFound")}
	if !a.isAvailable(family) {
		found = webui.Row{Kind: webui.KindStatus, Warn: true,
			Label: p.T("serviceNotFound"), Detail: p.T("serviceNotFound." + family)}
	}
	section.Rows = append(section.Rows, found)
	timeout := func(key string, value int) webui.Row {
		return f.input(key, p.T("timeout"), strconv.Itoa(value), "number", "5", "300", p.T("timeoutDetail"))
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
		// The key is write-only: the page says whether one is stored and never
		// sends it back.
		key := f.input("cursor.apiKey", p.T("cursorAPIKey"), "", "password", "", "", p.T("cursorAPIKeyDetail"))
		key.Placeholder = p.T("apiKeyUnset")
		if editable.CursorAPIKeySet {
			key.Placeholder = p.T("apiKeySet")
		}
		section.Rows = append(section.Rows, key)
		if editable.CursorAPIKeySet {
			section.Rows = append(section.Rows, webui.Row{
				ID: idCursorKeyClear, Label: p.T("clearAPIKey"), Kind: webui.KindAction,
				Confirm: p.T("confirmClearKey"), Done: p.T("removed"), Heavy: true,
			})
		}
		section.Rows = append(section.Rows, timeout("cursor.timeoutSeconds", editable.CursorTimeout))
	}
	return section
}
