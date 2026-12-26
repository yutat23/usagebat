package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/history"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/provider"
	"github.com/yutat23/usagebat/internal/tray"
	"github.com/yutat23/usagebat/internal/webui"
)

// recordedApp is an app with a week of history behind it, which is what the
// charts need before they have anything to draw.
func recordedApp(t *testing.T) *app {
	t.Helper()
	path := filepath.Join(t.TempDir(), "history.jsonl")
	recorder := history.NewAt(path, history.Options{Interval: time.Minute})

	start := time.Now().Add(-48 * time.Hour)
	remaining := 100.0
	for i := 0; i < 90; i++ {
		if remaining -= 4; remaining < 10 {
			remaining = 100
		}
		snap := &model.Snapshot{Sources: []model.SourceStatus{{
			ID: model.SourceClaudeCode, Name: "Claude Code",
			Windows: map[model.Window]model.WindowStatus{
				model.Window5h: {Known: true, UsedPercent: 100 - remaining},
			},
			Tokens: map[model.Window]model.Tokens{
				model.Window5h: {Input: int64(i) * 1000},
			},
		}}}
		if _, err := recorder.Observe(snap, start.Add(time.Duration(i)*30*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}

	a := &app{cfg: config.Default(), recorder: recorder, refresh: make(chan struct{}, 1)}
	a.snap.Store(&model.Snapshot{Sources: []model.SourceStatus{{
		ID: model.SourceClaudeCode, Name: "Claude Code",
		Windows: map[model.Window]model.WindowStatus{model.Window5h: {Known: true}},
	}}})
	return a
}

func TestPageDrawsChartsFromHistory(t *testing.T) {
	page := recordedApp(t).settingsPage()

	var charts []webui.Row
	for _, section := range page.Sections {
		for _, row := range section.Rows {
			if row.Kind == webui.KindChart {
				charts = append(charts, row)
			}
		}
	}
	if len(charts) == 0 {
		t.Fatalf("no charts on the page: %+v", page.Sections)
	}
	for _, chart := range charts {
		markup := string(chart.SVG)
		if !strings.Contains(markup, "<svg") || !strings.Contains(markup, "<rect") {
			t.Errorf("chart %q carries no drawing", chart.Label)
		}
		// Both themes are sent and the page's media query keeps one; a chart
		// with only one would be invisible in the other theme.
		if !strings.Contains(markup, "only-light") || !strings.Contains(markup, "only-dark") {
			t.Errorf("chart %q was not rendered for both themes", chart.Label)
		}
	}
}

func TestMascotIsDrawnForBothThemes(t *testing.T) {
	html := string(recordedApp(t).settingsPage().Mascot)
	if !strings.Contains(html, "only-light") || !strings.Contains(html, "only-dark") {
		t.Fatal("mascot was not drawn for both themes")
	}
}

// Turning recording off has to stop the charts as well, or the screen keeps
// showing data the user asked it to stop collecting.
func TestPageWithoutHistoryExplainsItself(t *testing.T) {
	a := recordedApp(t)
	a.cfg.History.Enabled = false

	explained := false
	for _, section := range a.settingsPage().Sections {
		for _, row := range section.Rows {
			if row.Kind == webui.KindChart {
				t.Fatalf("charts drawn while recording is off: %q", row.Label)
			}
			explained = explained || row.Label == i18n.New("auto").T("chartsHistoryOff")
		}
	}
	if !explained {
		t.Error("the page does not say the charts need history turned on")
	}
}

// Charts and settings share one screen but remain separate groups: the
// overview tiles its cards and charts, and settings stay in their tabs.
func TestChartsAndSettingsAreSeparateAreas(t *testing.T) {
	page := recordedApp(t).settingsPage()

	var charts, controls int
	for _, section := range page.Main() {
		for _, row := range section.Rows {
			if row.Kind == webui.KindChart {
				charts++
			}
			// The overview carries only what controls the overview itself.
			if row.ID != "" && row.ID != idRefresh && row.ID != "setting:overview.rangeDays" &&
				!strings.HasPrefix(row.ID, idOverviewWindowPfx) {
				t.Errorf("setting %q is in the chart column", row.ID)
			}
		}
		if row := section.Rows[0]; (row.Kind == webui.KindChart || row.Kind == webui.KindTile) && !section.Grid {
			t.Errorf("section %q does not tile", section.Title)
		}
	}
	for _, section := range page.Aside() {
		for _, row := range section.Rows {
			if row.Kind == webui.KindChart {
				t.Errorf("chart %q is in the settings column", row.Label)
			}
			if row.ID != "" {
				controls++
			}
		}
	}
	if charts == 0 || controls == 0 {
		t.Fatalf("panes = %d charts, %d controls; want both filled", charts, controls)
	}
}

// The sidebar has a panel per service, in the user's order, then the
// settings that apply to all of them.
func TestSettingsPageUsesFocusedNavigationGroups(t *testing.T) {
	a := recordedApp(t)
	groups := a.settingsPage().SettingsGroups()
	var want []string
	for _, family := range a.cfg.Services() {
		want = append(want, servicePanel(family))
	}
	want = append(want, panelIcon, panelNotifications, panelHistory, panelAppearance, panelGeneral)
	if len(groups) != len(want) {
		t.Fatalf("groups = %+v, want %v", groups, want)
	}
	for i, id := range want {
		if groups[i].ID != id || groups[i].Title == "" || len(groups[i].Sections) == 0 {
			t.Errorf("group %d = %+v, want populated %q", i, groups[i], id)
		}
	}
}

func TestSettingsPageOffersProfileOrderingControls(t *testing.T) {
	a := recordedApp(t)
	a.cfg.Sources.Codex.Profiles = []config.Profile{
		{Path: "~/.codex-w", Label: "Work"},
		{Path: "~/.codex-p", Label: "Personal"},
	}
	rows := map[string]webui.Row{}
	for _, row := range allRows(a.settingsPage()) {
		rows[row.ID] = row
	}
	for _, want := range []string{"profile:move:0:down", "profile:move:1:up", "profile:remove:0"} {
		if row, ok := rows[want]; !ok || row.Disabled {
			t.Errorf("settings page is missing %q", want)
		}
	}
	for _, impossible := range []string{"profile:move:0:up", "profile:move:1:down"} {
		if !rows[impossible].Disabled {
			t.Errorf("settings page offered impossible move %q", impossible)
		}
	}
}

// A provider that reports no tokens used to get a chart-sized frame saying
// "no data", which costs as much room as a real chart and says less.
func TestChartsAreOmittedWhenThereIsNothingToPlot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	recorder := history.NewAt(path, history.Options{Interval: time.Minute})

	start := time.Now().Add(-6 * time.Hour)
	for i := 0; i < 20; i++ {
		// Codex reports headroom but no per-window token tally.
		snap := &model.Snapshot{Sources: []model.SourceStatus{{
			ID: model.SourceCodex, Name: "Codex",
			Windows: map[model.Window]model.WindowStatus{
				model.WindowMonthly: {Known: true, UsedPercent: float64(i)},
			},
		}}}
		if _, err := recorder.Observe(snap, start.Add(time.Duration(i)*10*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}

	a := &app{cfg: config.Default(), recorder: recorder, refresh: make(chan struct{}, 1)}
	a.snap.Store(&model.Snapshot{Sources: []model.SourceStatus{{
		ID: model.SourceCodex, Name: "Codex",
		Windows: map[model.Window]model.WindowStatus{model.WindowMonthly: {Known: true}},
	}}})

	page := a.settingsPage()
	var headroom, tokens int
	for _, section := range page.Main() {
		for _, row := range section.Rows {
			if row.Kind != webui.KindChart {
				continue
			}
			if strings.Contains(section.Title, "Token") || strings.Contains(section.Title, "トークン") {
				tokens++
			} else {
				headroom++
			}
		}
	}
	if headroom == 0 {
		t.Fatal("the headroom chart is missing; that series does have data")
	}
	if tokens != 0 {
		t.Errorf("drew %d token charts for a provider that reports no tokens", tokens)
	}
}

// allRows is every row on the page, including those beside section titles,
// with each button of a segmented, chip or button row as a row of its own
// carrying the id it posts.
func allRows(page webui.Page) []webui.Row {
	var out []webui.Row
	for _, section := range page.Sections {
		for _, row := range append(append([]webui.Row(nil), section.Tools...), section.Rows...) {
			out = append(out, row)
			if row.Kind != webui.KindSegment && row.Kind != webui.KindChips && row.Kind != webui.KindButtons {
				continue
			}
			for _, option := range row.Options {
				out = append(out, webui.Row{ID: option.Value, Label: option.Label, Detail: row.Detail,
					Kind: row.Kind, Checked: option.Checked, Disabled: option.Disabled})
			}
		}
	}
	return out
}

func TestChartRowsCarryHoverReadout(t *testing.T) {
	found := false
	for _, row := range allRows(recordedApp(t).settingsPage()) {
		if row.Kind != webui.KindChart {
			continue
		}
		if !strings.Contains(row.Hover, `"k":"line"`) && !strings.Contains(row.Hover, `"k":"bar"`) &&
			!strings.Contains(row.Hover, `"k":"heat"`) {
			t.Errorf("chart %q has no supported hover readout", row.Label)
			continue
		}
		found = true
	}
	if !found {
		t.Fatal("no charts on the page")
	}
}

func TestInputRowsHavePlaceholders(t *testing.T) {
	got := map[string]string{}
	for _, row := range allRows(recordedApp(t).settingsPage()) {
		if row.Kind != webui.KindInput {
			continue
		}
		got[row.ID] = row.Placeholder
		if row.InputType == "color" {
			continue
		}
		if row.Placeholder == "" {
			t.Errorf("%s has no format placeholder", row.ID)
		}
	}
	wants := map[string]string{
		"setting:notifications.bankedResetExpiry.thresholdHours": "168, 24",
		"setting:notifications.limitThresholds.percents":         "50, 20",
		"setting:history.intervalMinutes":                        "5",
		"setting:claude.profiles.0.path":                         "auto",
	}
	for id, want := range wants {
		if got[id] != want {
			t.Errorf("%s placeholder = %q, want %q", id, got[id], want)
		}
	}
}

func TestSettingsPageKeepsDisplayPickers(t *testing.T) {
	ids := map[string]bool{}
	for _, row := range allRows(recordedApp(t).settingsPage()) {
		ids[row.ID] = true
	}
	for _, want := range []string{
		idSourcePfx + model.SourceClaudeCode,
		idLimitPfx + model.SourceClaudeCode + ":auto",
		idLimitPfx + model.SourceClaudeCode + ":manual",
		idModePfx + string(config.ModeBoth),
		idLanguagePfx + "auto",
	} {
		if !ids[want] {
			t.Errorf("settings page is missing %q", want)
		}
	}
}

// The screen is the only place these can be reached, so every row it offers
// has to be a row the click handler knows.
func TestSettingsPageRowsAreAllHandled(t *testing.T) {
	known := map[string]bool{
		idConfig: true, idAutostart: true, idNotifications: true,
		idHistory: true, idUpdateCheck: true, idLimitAlerts: true,
		idRefresh: true, idTestNotification: true, idClearHistory: true, idCheckUpdateNow: true,
	}
	prefixes := []string{idModePfx, idSourcePfx, idLimitPfx, idLanguagePfx, idCollectPfx,
		idServiceMovePfx, idOverviewWindowPfx, idResetColorsPfx, "setting:", "profile:", "claude-profile:"}

	for _, row := range allRows(recordedApp(t).settingsPage()) {
		if row.ID == "" || known[row.ID] {
			continue
		}
		handled := false
		for _, prefix := range prefixes {
			handled = handled || strings.HasPrefix(row.ID, prefix)
		}
		if !handled {
			t.Errorf("row %q has no handler", row.ID)
		}
	}
}

// Nothing arriving over a socket should be able to close the app.
func TestApplySettingRefusesQuit(t *testing.T) {
	a := &app{cfg: config.Default(), backend: &stubBackend{}, refresh: make(chan struct{}, 1)}
	a.updater.relaunch = func() error {
		t.Fatal("the settings page must not be able to restart")
		return nil
	}
	for _, id := range []string{idQuit, idRestart} {
		if err := a.applySetting(id, ""); err != nil {
			t.Fatal(err)
		}
	}
	if got := a.backend.(*stubBackend).quitCount(); got != 0 {
		t.Fatalf("quit count = %d; the settings page must not be able to quit", got)
	}
}

// A change the config refuses is reported to the page in the reader's
// language, instead of the page announcing a save that did not happen.
func TestRefusedChangesAreReportedNotSaved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Language = "ja"
	cfg.DisplaySources = []string{model.SourceCodex}
	a := &app{cfg: cfg, backend: &stubBackend{}, refresh: make(chan struct{}, 1)}

	err = a.applySetting(idSourcePfx+model.SourceCodex, "")
	if err == nil || !strings.Contains(err.Error(), "アイコンには1つ以上") {
		t.Fatalf("removing the last icon service: err = %v, want the Japanese refusal", err)
	}
	if err := a.applySetting("setting:refreshSeconds", "2"); err == nil || !strings.Contains(err.Error(), "5〜3600") {
		t.Fatalf("out-of-range interval: err = %v, want the range explained", err)
	}
}

// A colour change must not throw away the providers and the readings they
// cache; a change to an account must.
func TestOnlyChangesToSourcesRebuildProviders(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	marker := &countingProvider{}
	a := &app{cfg: cfg, backend: &stubBackend{}, refresh: make(chan struct{}, 1),
		providers: []provider.Provider{marker}}

	if err := a.applySetting("setting:colors.light.good", "#112233"); err != nil {
		t.Fatal(err)
	}
	if len(a.providers) != 1 || a.providers[0] != provider.Provider(marker) {
		t.Fatal("a colour change rebuilt the providers")
	}
	if err := a.applySetting("setting:codex.profiles.0.label", "Work"); err != nil {
		t.Fatal(err)
	}
	for _, p := range a.providers {
		if p == provider.Provider(marker) {
			t.Fatal("an account change kept the old providers")
		}
	}
}

// The sidebar lists services in the order the user chose, the icon panel
// can only move the first one down, and the icon's size or layout is offered
// only where the tray can use it.
func TestServicesFollowTheirOrder(t *testing.T) {
	a := recordedApp(t)
	a.cfg.ServiceOrder = []string{model.SourceCursor, model.SourceClaudeCode, model.SourceCodex, model.SourceAntigravity}
	page := a.settingsPage()
	var services []string
	for _, item := range page.Nav {
		if strings.HasPrefix(item.ID, "service-") {
			services = append(services, item.Title)
		}
	}
	if len(services) != 4 || services[0] != "Cursor" || services[1] != "Claude Code" {
		t.Fatalf("sidebar services = %v, want Cursor first", services)
	}
	if groups := page.SettingsGroups(); groups[0].ID != servicePanel(model.SourceCursor) {
		t.Errorf("first panel = %s, want Cursor's", groups[0].ID)
	}
	rows := map[string]webui.Row{}
	for _, row := range allRows(page) {
		rows[row.ID] = row
	}
	if !rows[idServiceMovePfx+model.SourceCursor+":up"].Disabled || rows[idServiceMovePfx+model.SourceCursor+":down"].Disabled {
		t.Error("the first service should only move down")
	}
	offered := func(prefix string) bool {
		for _, row := range allRows(a.settingsPage()) {
			if strings.HasPrefix(row.ID, prefix) {
				return true
			}
		}
		return false
	}
	if offered("setting:icon.windowsLayout") {
		t.Error("the Windows layout is offered without a square tray icon")
	}
	a.backend = &stubBackend{layout: tray.LayoutSquare}
	if !offered("setting:icon.windowsLayout=") {
		t.Error("the Windows layout is missing for a square tray icon")
	}
	a.backend = &stubBackend{layout: tray.LayoutStrip}
	if !offered("setting:icon.dotSize=") {
		t.Error("the menu bar icon size is missing for a strip icon")
	}
}

// A segmented choice posts its value in its id, and that sets the value.
func TestSegmentedChoicesSetTheirValue(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := &app{cfg: cfg, backend: &stubBackend{}, refresh: make(chan struct{}, 1)}
	if err := a.applySetting(settingChoice("overview.rangeDays", "3"), ""); err != nil {
		t.Fatal(err)
	}
	if days, _ := a.cfg.OverviewSettings(); days != 3 {
		t.Fatalf("range = %d days, want 3", days)
	}
}

// Picking periods by hand is only possible once automatic is off, and the
// last period picked says why it cannot be cleared.
func TestPeriodRowsExplainWhatTheyCannotDo(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	a := recordedApp(t)
	rows := map[string]webui.Row{}
	for _, row := range allRows(a.settingsPage()) {
		rows[row.ID] = row
	}
	if _, ok := rows[idLimitPfx+model.SourceClaudeCode+":5h"]; ok {
		t.Error("periods should not be offered while automatic is on")
	}
	if rows[idLimitPfx+model.SourceClaudeCode+":auto"].Detail == "" {
		t.Error("automatic should say which period it picked")
	}
	if err := a.cfg.SetAutoShortest(model.SourceClaudeCode, false); err != nil {
		t.Fatal(err)
	}
	for _, row := range allRows(a.settingsPage()) {
		if row.ID == idLimitPfx+model.SourceClaudeCode+":5h" && (!row.Disabled || row.Detail == "") {
			t.Errorf("the only period picked should be locked with a reason: %+v", row)
		}
	}
}

// The charts come in the user's service order, and in the same order on every
// load: they used to follow map iteration and shuffle between reloads.
func TestChartSeriesFollowTheServiceOrder(t *testing.T) {
	cfg := config.Default()
	cfg.ServiceOrder = []string{model.SourceCodex, model.SourceClaudeCode, model.SourceCursor, model.SourceAntigravity}
	snap := &model.Snapshot{Sources: []model.SourceStatus{
		{ID: model.SourceClaudeCode}, {ID: "codex:b"}, {ID: "codex:a"},
	}}
	entries := []history.Entry{
		{Source: model.SourceClaudeCode, Window: model.WindowWeekly},
		{Source: model.SourceClaudeCode, Window: model.Window5h},
		{Source: "codex:a", Window: model.Window5h},
		{Source: "codex:b", Window: model.Window5h},
		{Source: model.SourceCodex, Window: model.WindowMonthly}, // not a chosen period
	}
	samples := []history.Sample{{At: 1, Entries: entries}}
	windows := []model.Window{model.Window5h, model.WindowWeekly}

	want := []string{"codex:b/5h", "codex:a/5h", "claude-code/5h", "claude-code/weekly"}
	for run := 0; run < 20; run++ {
		var got []string
		for _, s := range chartSeries(cfg, snap, samples, windows) {
			got = append(got, s.Source+"/"+string(s.Window))
		}
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Fatalf("series = %v, want %v", got, want)
		}
	}
}

// Every account gets a card saying where it stands, including one still being
// read and one that failed, with what to do about a sign-in problem.
func TestStatusCardsCoverEveryAccount(t *testing.T) {
	a := recordedApp(t)
	a.cfg.Language = "en"
	a.snap.Store(&model.Snapshot{Sources: []model.SourceStatus{
		{ID: model.SourceClaudeCode, Name: "Claude Code", UpdatedAt: time.Now(),
			Windows: map[model.Window]model.WindowStatus{model.Window5h: {Known: true, UsedPercent: 38}}},
		{ID: model.SourceCursor, Name: "Cursor", Err: "not logged in"},
		{ID: model.SourceCodex, Name: "Codex", Pending: true},
	}})
	cards := map[string]webui.Row{}
	for _, row := range a.settingsPage().Main()[0].Rows {
		if row.Kind == webui.KindTile {
			cards[row.Label] = row
		}
	}
	if c := cards["Claude Code"]; c.Big != "62%" || len(c.Meters) != 1 || c.Meters[0].Text != "62%" || c.Meters[0].Level != "good" {
		t.Errorf("Claude card = %+v", c)
	}
	if c := cards["Cursor"]; !c.Warn || len(c.Lines) < 2 || !strings.Contains(c.Lines[1], "agent login") {
		t.Errorf("Cursor card = %+v, want a warning with the sign-in remedy", c)
	}
	if got := cards["Codex"].Lines; len(got) != 1 || got[0] != "Fetching…" {
		t.Errorf("Codex card = %v", got)
	}
}

// A Codex home found beside the standard one is offered with one click, and
// a path is checked against the disk before it becomes an account.
func TestAccountsAreFoundAndChecked(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("CODEX_HOME", "")
	for _, sub := range []string{".codex/sessions", ".codex-work/sessions", ".codex-empty"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	a := &app{cfg: cfg, backend: &stubBackend{}, refresh: make(chan struct{}, 1)}

	ids := map[string]bool{}
	for _, row := range allRows(a.settingsPage()) {
		ids[row.ID] = true
	}
	if !ids["profile"+addPathSuffix+"~/.codex-work"] {
		t.Fatal("the used ~/.codex-work is not offered")
	}
	if ids["profile"+addPathSuffix+"~/.codex"] || ids["profile"+addPathSuffix+"~/.codex-empty"] {
		t.Fatal("offered a home that is already listed or never used")
	}

	for path, code := range map[string]string{
		"~/.codex-missing": config.ProblemPathMissing,
		"~/.codex-empty":   config.ProblemNoSessions,
		"~/.codex":         config.ProblemDuplicateProfile,
	} {
		if _, err := a.applyAccountRow("profile:add", path); err == nil {
			t.Errorf("adding %s was accepted", path)
		} else if p, ok := config.AsProblem(err); !ok || p.Code != code {
			t.Errorf("adding %s: %v, want %s", path, err, code)
		}
	}
	if err := a.applySetting("profile"+addPathSuffix+"~/.codex-work", ""); err != nil {
		t.Fatal(err)
	}
	if got := a.cfg.EditableSettings().CodexProfiles; len(got) != 2 || got[1].Path != "~/.codex-work" {
		t.Fatalf("profiles = %+v", got)
	}
	// Pointing an existing account at a directory that is not there fails
	// before anything is saved.
	if err := a.applySetting("setting:codex.profiles.1.path", "~/.codex-missing"); err == nil {
		t.Fatal("an account was pointed at a missing directory")
	}
}

// A configured Cursor key is reported, never shown or editable.
func TestCursorKeyIsNeverRendered(t *testing.T) {
	a := recordedApp(t)
	a.cfg.Sources.Cursor.APIKey = "secret-key-123"
	reported := false
	for _, row := range allRows(a.settingsPage()) {
		for _, text := range []string{row.ID, row.Value, row.Placeholder, row.Detail, row.Label} {
			if strings.Contains(text, "secret") {
				t.Fatalf("row %q leaks the key", row.ID)
			}
		}
		if strings.Contains(row.ID, "apiKey") {
			t.Fatalf("row %q edits the key", row.ID)
		}
		reported = reported || row.Label == i18n.New("auto").T("cursorAPIKeySet")
	}
	if !reported {
		t.Fatal("a configured key is not reported")
	}
}

// A field that only matters while its switch is on is locked while it is off.
func TestDependentFieldsFollowTheirSwitch(t *testing.T) {
	a := recordedApp(t)
	a.cfg.History.Enabled = false
	a.cfg.UpdateCheck.Enabled = false
	a.cfg.Notifications.LimitThresholds.Enabled = true
	rows := map[string]webui.Row{}
	for _, row := range allRows(a.settingsPage()) {
		rows[row.ID] = row
	}
	for id, locked := range map[string]bool{
		"setting:history.intervalMinutes":                true,
		"setting:history.retentionDays":                  true,
		"setting:updateCheck.intervalHours":              true,
		"setting:notifications.limitThresholds.percents": false,
	} {
		if rows[id].Disabled != locked {
			t.Errorf("%s disabled = %v, want %v", id, rows[id].Disabled, locked)
		}
	}
}

// Clearing history removes the file the charts are drawn from.
func TestClearingHistoryEmptiesTheCharts(t *testing.T) {
	a := recordedApp(t)
	a.backend = &stubBackend{}
	if a.recorder.Size() == 0 {
		t.Fatal("fixture has no history")
	}
	if err := a.applySetting(idClearHistory, ""); err != nil {
		t.Fatal(err)
	}
	if a.recorder.Size() != 0 {
		t.Fatal("history survived")
	}
	for _, row := range allRows(a.settingsPage()) {
		if row.Kind == webui.KindChart {
			t.Fatal("charts drawn after clearing history")
		}
		if row.ID == idClearHistory && !row.Disabled {
			t.Error("clearing an empty history is still offered")
		}
	}
}

// The appearance tab shows the icon in both themes and can undo a palette.
func TestAppearanceTabPreviewsAndResets(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	a := recordedApp(t)
	previews := 0
	page := a.settingsPage()
	for _, section := range page.Sections {
		for _, row := range section.Rows {
			if section.CategoryID == panelAppearance && row.Kind == webui.KindPreview &&
				strings.HasPrefix(string(row.Image), "data:image/png;base64,") {
				previews++
			}
		}
	}
	for _, row := range allRows(page) {
		if row.ID == idResetColorsPfx+"light" && !row.Disabled {
			t.Error("restoring colours that are already the defaults is offered")
		}
	}
	if previews != 2 {
		t.Fatalf("previews = %d, want light and dark", previews)
	}
	if err := a.applySetting("setting:colors.light.good", "#000000"); err != nil {
		t.Fatal(err)
	}
	if err := a.applySetting(idResetColorsPfx+"light", ""); err != nil {
		t.Fatal(err)
	}
	if got := a.cfg.EditableSettings().Colors.Light.Good; got != config.Default().Colors.Light.Good {
		t.Fatalf("light good = %s after reset", got)
	}
}

func TestContrastRatio(t *testing.T) {
	if got := contrast("#FFFFFF", "#000000"); got < 20.9 || got > 21.1 {
		t.Errorf("white on black = %.2f, want 21", got)
	}
	if got := contrast("#777777", "#777777"); got != 1 {
		t.Errorf("same colour = %.2f, want 1", got)
	}
}

// Every chart on the overview can be drawn again large, from the id it
// carries, on a bigger canvas than the grid's.
func TestEveryChartCanBeEnlarged(t *testing.T) {
	a := recordedApp(t)
	n := 0
	for _, row := range allRows(a.settingsPage()) {
		if row.Kind != webui.KindChart {
			continue
		}
		n++
		if row.Zoom == "" || row.ZoomLabel == "" {
			t.Errorf("chart %q cannot be enlarged", row.Label)
			continue
		}
		large, ok := a.zoomChart(row.Zoom)
		// The heatmap has a fixed grid; only the others are redrawn larger.
		redrawn := large.SVG != row.SVG || strings.HasPrefix(row.Zoom, chartActivity+":")
		if !ok || !strings.HasSuffix(large.Label, " · "+row.Label) || !redrawn || large.Hover == "" {
			t.Errorf("enlarged %q = %v, %+v", row.Zoom, ok, large.Label)
		}
	}
	if n == 0 {
		t.Fatal("no charts on the page")
	}
	if _, ok := a.zoomChart("remaining:5h:nobody"); ok {
		t.Error("drew a chart that is not on the page")
	}
}
