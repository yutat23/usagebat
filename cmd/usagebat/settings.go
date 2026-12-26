package main

import (
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/version"
	"github.com/yutat23/usagebat/internal/webui"
)

// The settings screen is served to the browser rather than drawn as a window.
// One page covers both platforms, and the rows reuse the identifiers the tray
// menu already dispatches, so a setting has a single implementation.

// openSettings starts the local server if needed and points the browser at it.
func (a *app) openSettings() {
	url, err := a.settings.Open()
	if err != nil {
		log.Printf("settings: %v", err)
		// Losing the screen should not lose access to the settings; the file
		// is what it was editing anyway.
		if err := openPath(a.currentConfig().FilePath()); err != nil {
			log.Printf("open config: %v", err)
		}
		return
	}
	if err := openPath(url); err != nil {
		log.Printf("open browser: %v", err)
	}
}

// applySetting handles a row the user clicked on the settings page.
//
// It runs the same handler the tray menu uses, so a setting behaves
// identically wherever it is changed, and it returns only once the change has
// taken effect: the page the browser draws next has to show the new state, not
// the one it already had.
func (a *app) applySetting(id, value string) error {
	err := a.applyRow(id, value)
	if err == nil {
		return nil
	}
	log.Printf("settings %s: %v", id, err)
	p := i18n.New(a.currentConfig().LanguageSetting())
	if errors.Is(err, errRefreshTimeout) {
		return errors.New(p.T("refreshTimedOut"))
	}
	return errors.New(p.Explain(err))
}

// errRefreshTimeout reports a refresh still running when the page stopped
// waiting for it. The refresh itself carries on.
var errRefreshTimeout = errors.New("refresh did not finish in time")

func (a *app) applyRow(id, value string) error {
	switch id {
	case idQuit, idRestart:
		// Only the native tray menu can quit or restart the app directly.
		return nil
	case idRefresh:
		return a.refreshAndWait()
	}
	if handled, err := a.applyAccountRow(id, value); handled || err != nil {
		return err
	}
	if handled, err := a.applyDataRow(id); handled {
		return err
	}
	if theme, ok := strings.CutPrefix(id, idResetColorsPfx); ok {
		return a.change(func(c *config.Config) error { return c.ResetThemeColors(theme) })
	}
	if strings.HasPrefix(id, "claude-profile:remove:") {
		index, err := strconv.Atoi(strings.TrimPrefix(id, "claude-profile:remove:"))
		if err != nil {
			return fmt.Errorf("invalid Claude profile")
		}
		return a.change(func(c *config.Config) error { return c.RemoveClaudeProfile(index) })
	}
	if strings.HasPrefix(id, "claude-profile:move:") {
		parts := strings.Split(strings.TrimPrefix(id, "claude-profile:move:"), ":")
		if len(parts) != 2 {
			return fmt.Errorf("invalid Claude profile move")
		}
		index, err := strconv.Atoi(parts[0])
		if err != nil {
			return fmt.Errorf("invalid Claude profile move")
		}
		offset := -1
		if parts[1] == "down" {
			offset = 1
		} else if parts[1] != "up" {
			return fmt.Errorf("invalid Claude profile move")
		}
		return a.change(func(c *config.Config) error {
			return c.MoveClaudeProfile(index, offset)
		})
	}
	if strings.HasPrefix(id, "profile:remove:") {
		index, err := strconv.Atoi(strings.TrimPrefix(id, "profile:remove:"))
		if err != nil {
			return fmt.Errorf("invalid profile")
		}
		return a.change(func(c *config.Config) error { return c.RemoveCodexProfile(index) })
	}
	if strings.HasPrefix(id, "profile:move:") {
		parts := strings.Split(strings.TrimPrefix(id, "profile:move:"), ":")
		if len(parts) != 2 {
			return fmt.Errorf("invalid profile move")
		}
		index, err := strconv.Atoi(parts[0])
		if err != nil {
			return fmt.Errorf("invalid profile move")
		}
		offset := -1
		if parts[1] == "down" {
			offset = 1
		} else if parts[1] != "up" {
			return fmt.Errorf("invalid profile move")
		}
		return a.change(func(c *config.Config) error {
			return c.MoveCodexProfile(index, offset)
		})
	}
	if strings.HasPrefix(id, "setting:") {
		key := strings.TrimPrefix(id, "setting:")
		// A segmented choice carries its value in the id, since a button
		// posts only its own name and value.
		if k, v, ok := strings.Cut(key, "="); ok {
			key, value = k, v
		}
		return a.change(func(c *config.Config) error {
			return c.SetEditableSetting(key, value)
		})
	}
	return a.perform(id)
}

// refreshWait bounds how long the settings page will sit on a refresh. A
// Claude reading goes out to the CLI, which has its own timeout.
const refreshWait = 30 * time.Second

// refreshAndWait asks the update loop for a collection and waits for it to
// land. Providers are only ever touched by that loop, so this cannot simply
// collect here; it watches for the loop to finish a collection instead.
func (a *app) refreshAndWait() error {
	ticket := a.requested.Add(1)
	if err := a.perform(idRefresh); err != nil {
		return err
	}

	deadline := time.Now().Add(refreshWait)
	for time.Now().Before(deadline) {
		if a.completed.Load() >= ticket {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errRefreshTimeout
}

// settingsPage builds the screen from the live config and the last snapshot.
// It runs per request, so the page can never show a stale value.
//
// Charts and settings share one screen, separated into focused tabs. A change
// can refresh its panel without opening another browser page.
func (a *app) settingsPage() webui.Page { return a.buildPage(true) }

// settingsPageLight is the page without its charts, which the script asks for
// after every change and keeps its own charts in place of.
func (a *app) settingsPageLight() webui.Page { return a.buildPage(false) }

func (a *app) buildPage(withCharts bool) webui.Page {
	cfg := a.currentConfig()
	snap := a.snap.Load()
	if snap == nil {
		snap = &model.Snapshot{}
	}
	p := i18n.New(cfg.LanguageSetting())
	f := fields{p: p, defaults: config.Default()}

	page := webui.Page{
		Title:             p.T("settingsTitle"),
		Version:           version.String(),
		OverviewLabel:     p.T("overview"),
		SettingsLabel:     p.T("settingsNavigation"),
		SavedLabel:        p.T("saved"),
		SaveErrorLabel:    p.T("saveFailed"),
		SessionEndedLabel: p.T("sessionEnded"),
		CloseLabel:        p.T("close"),
		Lang:              p.Language(),
		Footer:            p.T("viewOnGitHub"),
		FooterHref:        homepageURL,
		Mascot:            webui.Mascot(p.T("settingsTitle")),
		ChartsDeferred:    !withCharts,
	}
	if withCharts {
		page.Sections = a.overviewSections(cfg, snap, p, f)
	}
	page.Nav = a.navigation(cfg, snap, p)
	add := func(panel string, sections []webui.Section) {
		for _, s := range sections {
			if len(s.Rows) == 0 && len(s.Tools) == 0 {
				continue
			}
			s.Aside = true
			s.CategoryID = panel
			page.Sections = append(page.Sections, s)
		}
	}
	for _, family := range cfg.Services() {
		add(servicePanel(family), a.serviceSections(cfg, snap, p, f, family))
	}
	cells := a.trayCells(cfg, snap)
	design := a.iconDesign(cfg, len(cells))
	add(panelIcon, a.iconSections(cfg, design, cells, p))
	add(panelNotifications, a.notificationSections(cfg, p, f))
	add(panelHistory, a.historySections(cfg, p, f))
	add(panelAppearance, a.appearanceSections(cfg, design, p, f))
	add(panelGeneral, a.generalSections(cfg, snap, p, f))
	return page
}

// The settings panels, in sidebar order after the services.
const (
	panelIcon          = "icon"
	panelNotifications = "notifications"
	panelHistory       = "history"
	panelAppearance    = "appearance"
	panelGeneral       = "general"
)

func servicePanel(family string) string { return "service-" + family }

// navigation is the sidebar: the overview, each service with a dot saying
// how it is doing, then the settings that apply to all of them.
func (a *app) navigation(cfg *config.Config, snap *model.Snapshot, p i18n.Printer) []webui.NavItem {
	nav := []webui.NavItem{{ID: "overview", Title: p.T("overview"), Subtitle: p.T("overviewSubtitle")}}
	for _, family := range cfg.Services() {
		dot, label := serviceHealth(a, cfg, snap, family, p)
		nav = append(nav, webui.NavItem{
			ID: servicePanel(family), Title: serviceName(family), Group: p.T("navServices"),
			Subtitle: p.T("serviceSubtitle." + family), Dot: dot, DotLabel: label,
		})
	}
	for _, item := range []struct{ id, key string }{
		{panelIcon, "navIcon"}, {panelNotifications, "navNotifications"}, {panelHistory, "navHistory"},
		{panelAppearance, "navAppearance"}, {panelGeneral, "navGeneral"},
	} {
		nav = append(nav, webui.NavItem{
			ID: item.id, Title: p.T(item.key), Group: p.T("navSettings"), Subtitle: p.T(item.key + "Subtitle"),
		})
	}
	return nav
}

// serviceHealth is the sidebar dot for a service: off when it is not read,
// warn when it is read but missing or failing, ok otherwise.
func serviceHealth(a *app, cfg *config.Config, snap *model.Snapshot, family string, p i18n.Printer) (string, string) {
	if !cfg.Collecting(family) {
		return "off", p.T("healthOff")
	}
	if !a.isAvailable(family) {
		return "warn", p.T("serviceNotFound")
	}
	for _, src := range snap.Sources {
		if sourceFamily(src.ID) == family && src.Err != "" {
			return "warn", p.T("healthError")
		}
	}
	return "ok", p.T("healthOK")
}

// fields builds the editable rows of the page.
type fields struct {
	p        i18n.Printer
	defaults *config.Config
}

// input is a text or number field saved with its own button. Only number
// fields get a step: on a text field it would mean nothing.
func (f fields) input(key, label, value, inputType, min, max, detail string) webui.Row {
	row := webui.Row{
		ID: "setting:" + key, Label: label, Value: value, Kind: webui.KindInput,
		InputType: inputType, Min: min, Max: max, Detail: detail,
		Placeholder: inputPlaceholder(key, f.defaults, f.p), SubmitLabel: f.p.T("save"),
	}
	if inputType == "number" {
		row.Step = "1"
	}
	return row
}

// number is a whole-number field with its unit after it and its range in
// the description.
func (f fields) number(key, label string, value, min, max int, unit, detail string) webui.Row {
	row := f.input(key, label, strconv.Itoa(value), "number", strconv.Itoa(min), strconv.Itoa(max), "")
	row.Unit = unit
	row.Detail = fmt.Sprintf(f.p.T("rangeDetail"), min, max)
	if detail != "" {
		// A Japanese sentence ends in its own full stop and takes no space.
		sep := " "
		if strings.HasSuffix(detail, "。") {
			sep = ""
		}
		row.Detail = detail + sep + row.Detail
	}
	return row
}

func (f fields) selectRow(key, label, value string, options []webui.Option) webui.Row {
	return webui.Row{
		ID: "setting:" + key, Label: label, Value: value, Kind: webui.KindSelect,
		Options: options, SubmitLabel: f.p.T("save"),
	}
}

// inputPlaceholder is the format hint shown once the field is empty. It uses
// the shipped defaults so the example cannot drift from a valid value.
func inputPlaceholder(key string, defaults *config.Config, p i18n.Printer) string {
	switch {
	case key == "refreshSeconds":
		return strconv.Itoa(defaults.RefreshSeconds)
	case key == "notifications.bankedResetExpiry.thresholdHours":
		return joinInts(defaults.Notifications.BankedResetExpiry.ThresholdHours)
	case key == "notifications.limitThresholds.percents":
		return joinInts(defaults.Notifications.LimitThresholds.Percents)
	case key == "history.intervalMinutes":
		return strconv.Itoa(defaults.History.IntervalMinutes)
	case key == "history.retentionDays":
		return strconv.Itoa(defaults.History.RetentionDays)
	case key == "claude.timeoutSeconds":
		return strconv.Itoa(defaults.Sources.ClaudeCode.UsageCommand.TimeoutSeconds)
	case key == "codex.timeoutSeconds":
		return strconv.Itoa(defaults.Sources.Codex.TimeoutSeconds)
	case key == "cursor.timeoutSeconds":
		return strconv.Itoa(defaults.Sources.Cursor.TimeoutSeconds)
	case key == "updateCheck.intervalHours":
		return strconv.Itoa(defaults.UpdateCheck.IntervalHours)
	case key == "colors.warnBelow":
		return strconv.FormatFloat(defaults.Colors.WarnBelow, 'f', -1, 64)
	case key == "colors.criticalBelow":
		return strconv.FormatFloat(defaults.Colors.CriticalBelow, 'f', -1, 64)
	case strings.HasSuffix(key, ".path"):
		return "auto"
	case strings.HasSuffix(key, ".label"):
		return p.T("profileLabelPlaceholder")
	case strings.HasSuffix(key, ".short"):
		return p.T("profileShortPlaceholder")
	default:
		return ""
	}
}

func joinInts(values []int) string {
	parts := make([]string, 0, len(values))
	for _, value := range values {
		parts = append(parts, strconv.Itoa(value))
	}
	return strings.Join(parts, ", ")
}
