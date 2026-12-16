package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/history"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/notify"
	"github.com/yutat23/usagebat/internal/status"
	"github.com/yutat23/usagebat/internal/webui"
)

func plannerFixture(t *testing.T) *app {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "XDG_CONFIG_HOME", "AppData"} {
		t.Setenv(k, dir)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Language = "ja"
	a := &app{cfg: cfg, backend: &stubBackend{}, recorder: history.NewAt(filepath.Join(dir, "history.jsonl"), history.Options{Interval: time.Minute}), refresh: make(chan struct{}, 1), notifier: notify.New(), settings: &webui.Server{}}
	now := time.Now()
	for i := 30; i >= 0; i -= 5 {
		at := now.Add(-time.Duration(i) * time.Minute)
		snap := &model.Snapshot{UpdatedAt: at}
		for j, id := range []string{"codex", "claude-code", "antigravity"} {
			rate := []float64{.4, .2, 0}[j]
			snap.Sources = append(snap.Sources, model.SourceStatus{ID: id, Name: []string{"Codex", "Claude Code", "Antigravity (Gemini)"}[j], UpdatedAt: at, Windows: map[model.Window]model.WindowStatus{
				model.Window5h:     {Window: model.Window5h, Known: true, UsedPercent: []float64{82, 28, 9}[j] - float64(i)*rate, ResetsAt: now.Add(time.Duration(80+j*80) * time.Minute)},
				model.WindowWeekly: {Window: model.WindowWeekly, Known: true, UsedPercent: []float64{36, 52, 17}[j] - float64(i)*rate/5, ResetsAt: now.Add(time.Duration(96-j*25) * time.Hour)},
			}})
		}
		if _, err := a.recorder.Observe(snap, at); err != nil {
			t.Fatal(err)
		}
		a.snap.Store(snap)
	}
	a.settings.Panel = a.plannerHandler()
	return a
}
func TestPlannerAPI(t *testing.T) {
	a := plannerFixture(t)
	route := func(method, path, text string, auth bool) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, "/planner/"+path, strings.NewReader(text))
		if auth {
			r.Header.Set("X-Usagebat", "1")
		}
		a.settings.Panel.ServeHTTP(w, r)
		return w
	}
	for _, path := range []string{"widget", "popup", "dashboard", "app.js", "data", "history"} {
		w := route("GET", path, "", false)
		if w.Code != http.StatusOK || w.Body.Len() < 50 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	text := `{"action":"preferences","prefs":{"theme":"minimal","days":62}}`
	if route("POST", "action", text, false).Code != 403 {
		t.Fatal("untrusted action")
	}
	if route("POST", "action", text, true).Code != 200 || a.cfg.Preferences().Theme != "minimal" {
		t.Fatal("preferences")
	}
	if err := a.applySetting(settingChoice("planner.theme", "lcd"), ""); err != nil || a.cfg.Preferences().Theme != "lcd" {
		t.Fatal(err)
	}
	if a.cfg.Preferences().CompareAccounts {
		t.Fatal("existing quick view should remain the default")
	}
	if err := a.applySetting(settingChoice("planner.compareAccounts", "true"), ""); err != nil {
		t.Fatal(err)
	}
	if err := a.applySetting(settingChoice("planner.compareAccounts", "invalid"), ""); err == nil {
		t.Fatal("accepted invalid layout")
	}
	if route("POST", "action", `{"action":"preferences","prefs":{"weekly":true}}`, true).Code != 200 {
		t.Fatal("partial preference update")
	}
	reloaded, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if p := reloaded.Preferences(); !p.CompareAccounts || !p.Weekly || p.Theme != "lcd" || p.Days != 62 {
		t.Fatalf("preferences did not persist together: %+v", p)
	}
	if route("POST", "action", `{"action":"quit"}`, true).Code != 400 {
		t.Fatal("unexpected action")
	}
}
func TestWorkLog(t *testing.T) {
	a := plannerFixture(t)
	dir := t.TempDir()
	now := time.Now()
	acc := statusReport(a.cfg, a.snap.Load(), now).Accounts[0]
	if _, err := a.journal.update(dir, "start", "Review", acc, now); err != nil {
		t.Fatal(err)
	}
	var another workLog
	if _, err := another.update(dir, "start", "Nested", acc, now); err == nil {
		t.Fatal("overwrote task")
	}
	rows, err := another.update(dir, "stop", "", acc, now)
	if err != nil || len(rows) != 1 || rows[0].End == nil || len(rows[0].After) != 2 {
		t.Fatalf("work %+v %v", rows, err)
	}
}
func TestPlannerMCP(t *testing.T) {
	a := plannerFixture(t)
	input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}
{"jsonrpc":"2.0","method":"notifications/initialized"}
{"jsonrpc":"2.0","id":2,"method":"tools/list"}
{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"usagebat_status"}}
{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"usagebat_recommend","arguments":{"minutes":30}}}
{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"usagebat_recommend","arguments":{"minutes":-1}}}`
	var out bytes.Buffer
	if err := serveMCP(strings.NewReader(input), &out, func() (status.Report, error) {
		report := statusReport(a.cfg, a.snap.Load(), time.Now())
		report.Accounts[0].Note = "secret"
		return report, nil
	}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 5 || !strings.Contains(lines[4], "-32602") || strings.Contains(out.String(), "secret") || !strings.Contains(lines[2], "remainingPercent") || !strings.Contains(lines[3], "unknown") {
		t.Fatalf("bad MCP response: %s", out.String())
	}
	for _, line := range lines {
		if !json.Valid([]byte(line)) {
			t.Fatal(line)
		}
	}
}

// An optional browser check runs against the actual authenticated listener,
// using temporary config and synthetic accounts, never the user's providers.
func TestPlannerBrowser(t *testing.T) {
	script := os.Getenv("USAGEBAT_BROWSER_TEST")
	if script == "" {
		t.Skip("set USAGEBAT_BROWSER_TEST to a Playwright script")
	}
	home := os.Getenv("HOME")
	a := plannerFixture(t)
	a.settings.Render = a.settingsPage
	a.settings.RenderLight = a.settingsPageLight
	a.settings.Activate = a.applySetting
	url, err := a.settings.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer a.settings.Close()
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			select {
			case <-done:
				return
			case <-a.refresh:
				a.completed.Store(a.requested.Load())
			}
		}
	}()
	cmd := exec.Command("node", script, strings.Replace(url, "/?t=", "/planner/popup?t=", 1))
	cmd.Env = append(os.Environ(), "HOME="+home)
	out, err := cmd.CombinedOutput()
	fmt.Print(string(out))
	if err != nil {
		t.Fatal(err)
	}
}

func TestWorkRefreshIgnoresEarlierCollection(t *testing.T) {
	a := &app{refresh: make(chan struct{}, 1)}
	done := make(chan error, 1)
	go func() { done <- a.refreshAndWait() }()
	<-a.refresh
	a.collections.Add(1)
	select {
	case <-done:
		t.Fatal("used the collection already in flight")
	case <-time.After(100 * time.Millisecond):
	}
	a.completed.Store(a.requested.Load())
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("did not complete")
	}
}

func TestSwitcherSettingsAndReports(t *testing.T) {
	a := plannerFixture(t)
	if a.cfg.EditableSettings().CodexSwitcher {
		t.Fatal("must opt in")
	}
	const id = "codex:sw-1234567890abcdef12345678"
	const other = "codex:sw-abcdef123456789012345678"
	if err := a.applySetting(settingChoice("codex.switcher", "true"), ""); err != nil {
		t.Fatal(err)
	}
	if err := a.applySetting("setting:codex.switcherLabels."+id, "Work"); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.Load()
	if err != nil || !loaded.Sources.Codex.Switcher || loaded.Sources.Codex.SwitcherLabels[id] != "Work" {
		t.Fatal("settings did not persist")
	}
	if err := a.cfg.SetEditableSetting("codex.switcherLabels.private", "private"); err == nil {
		t.Fatal("accepted invalid key")
	}
	now := time.Now()
	src := a.snap.Load().Sources[0]
	src.ID, src.Name, src.Short, src.Switcher = id, "Work", "C1", "active"
	idle := model.SourceStatus{ID: other, Name: "Home", Short: "C2", Switcher: "inactive"}
	snap := &model.Snapshot{Sources: []model.SourceStatus{src, idle}, UpdatedAt: now}
	a.snap.Store(snap)
	cells := watchedGauges(displayCells(a.cfg, snap))
	if len(cells) != 1 || cells[0].Source != id || cells[0].Name != "Work" {
		t.Fatalf("gauges: %+v", cells)
	}
	prev := src
	prev.ID = other
	a.recorder = history.NewAt(filepath.Join(t.TempDir(), "history.jsonl"), history.Options{})
	if _, err := a.recorder.Observe(&model.Snapshot{Sources: []model.SourceStatus{prev}}, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	a.settings.Panel.ServeHTTP(w, httptest.NewRequest("GET", "/planner/data", nil))
	var result struct {
		Report   status.Report
		Previous map[string]history.Sample
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result.Previous[other].Entries) != 2 || len(result.Report.Accounts[1].Limits) != 0 || result.Report.Accounts[1].Switcher != "inactive" {
		t.Fatal("mixed historical and current readings")
	}
}
