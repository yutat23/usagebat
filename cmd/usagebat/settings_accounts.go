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

// addPathSuffix adds a detected directory: "profile:add-path:~/.codex-work".
const addPathSuffix = ":add-path:"

// profileKind is what differs between Claude and Codex accounts.
type profileKind struct {
	family        string
	settingPrefix string // "claude" → setting:claude.profiles.N.path
	actionID      string // "claude-profile" → claude-profile:remove:N
	example       string
	accountTitle  string
	pathDetail    string
	switcher      bool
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
			switcher: editable.CodexSwitcher, profiles: editable.CodexProfiles, candidates: codex.Candidates(),
			resolve: codex.ProfileHome, id: codex.ProfileID,
		},
	}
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
	return false, nil
}
