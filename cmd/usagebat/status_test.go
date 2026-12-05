package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/provider"
	"github.com/yutat23/usagebat/internal/status"
)

// The report follows the user's service order, carries every period with
// its reset, says what failed, and counts banked resets.
func TestStatusReportDescribesEveryAccount(t *testing.T) {
	cfg := config.Default()
	cfg.ServiceOrder = []string{model.SourceCodex, model.SourceClaudeCode, model.SourceCursor, model.SourceAntigravity}
	now := time.Now()
	resets := now.Add(2 * time.Hour)
	snap := &model.Snapshot{UpdatedAt: now, Sources: []model.SourceStatus{
		{ID: model.SourceClaudeCode, Name: "Claude Code", UpdatedAt: now, Windows: map[model.Window]model.WindowStatus{
			model.Window5h:     {Known: true, UsedPercent: 38.04, ResetsAt: resets},
			model.WindowWeekly: {Known: false},
		}},
		{ID: "codex:work", Name: "Codex · Work", Err: "not logged in",
			RateLimitResets: &model.RateLimitResetCredits{AvailableCount: 2, Credits: []model.RateLimitResetCredit{
				{ExpiresAt: now.Add(48 * time.Hour)}}}},
	}}

	report := statusReport(cfg, snap, now)
	if report.Version != status.SchemaVersion || !report.UpdatedAt.Equal(now) || len(report.Accounts) != 2 {
		t.Fatalf("report = %+v", report)
	}
	codex, claude := report.Accounts[0], report.Accounts[1]
	if codex.ID != "codex:work" || codex.Service != model.SourceCodex || codex.Error != "not logged in" ||
		codex.BankedResets == nil || codex.BankedResets.Available != 2 || codex.BankedResets.EarliestExpiry == nil {
		t.Errorf("codex = %+v, want first, with its error and banked resets", codex)
	}
	if len(claude.Limits) != 2 {
		t.Fatalf("claude limits = %+v", claude.Limits)
	}
	five, weekly := claude.Limits[0], claude.Limits[1]
	if five.Window != "5h" || *five.RemainingPercent != 62 || *five.UsedPercent != 38 || !five.ResetsAt.Equal(resets) {
		t.Errorf("5h = %+v", five)
	}
	if weekly.Known || weekly.RemainingPercent != nil {
		t.Errorf("an unknown period carries a figure: %+v", weekly)
	}
}

// The app answers a question asked just after launch with its first
// readings, not with an empty report.
func TestTheAppAnswersWithItsReadings(t *testing.T) {
	a := &app{cfg: config.Default(), refresh: make(chan struct{}, 1)}
	go func() {
		time.Sleep(100 * time.Millisecond)
		a.snap.Store(&model.Snapshot{UpdatedAt: time.Now(), Sources: []model.SourceStatus{{ID: model.SourceCursor, Name: "Cursor"}}})
		a.collections.Add(1)
	}()
	answer := a.answerStatus(status.CommandStatus)
	if answer.Error != "" || answer.Report == nil || len(answer.Report.Accounts) != 1 {
		t.Fatalf("answer = %+v", answer)
	}
}

// Without the app, a recent report on disk is returned as it is, without
// reading any service.
func TestARecentReportIsReadFromTheFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	path, err := status.FilePath()
	if err != nil {
		t.Fatal(err)
	}
	saved := statusReport(config.Default(), &model.Snapshot{UpdatedAt: time.Now(),
		Sources: []model.SourceStatus{{ID: model.SourceCodex, Name: "Codex"}}}, time.Now())
	if err := status.Write(path, saved); err != nil {
		t.Fatal(err)
	}
	report, err := obtainReport(false, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if report.Origin != "file" || len(report.Accounts) != 1 || report.Accounts[0].ID != model.SourceCodex {
		t.Fatalf("report = %+v, want the saved one", report)
	}
}

// With the app running, the command asks it over the socket, both for the
// latest figures and for a refresh, and never reads a service itself.
func TestTheCommandAsksTheRunningApp(t *testing.T) {
	// A socket address is limited to about a hundred bytes, which the
	// system temporary directory on macOS nearly uses up on its own.
	base := ""
	if runtime.GOOS != "windows" {
		base = "/tmp"
	}
	home, err := os.MkdirTemp(base, "ub")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("APPDATA", home)
	socket, err := status.SocketPath()
	if err != nil {
		t.Fatal(err)
	}
	if len(socket) > 100 {
		t.Skipf("socket path too long for this platform: %s", socket)
	}
	if err := os.MkdirAll(filepath.Dir(socket), 0o700); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	counting := &countingProvider{}
	a := &app{cfg: cfg, backend: &stubBackend{}, providers: []provider.Provider{counting}, refresh: make(chan struct{}, 1)}
	go a.serveStatus()
	// The update loop, without the tray: every refresh request is a collection.
	go func() {
		a.update()
		for range a.refresh {
			a.update()
		}
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := status.Ask(socket, status.CommandStatus, time.Second); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the app never answered on its socket")
		}
		time.Sleep(20 * time.Millisecond)
	}

	report, err := obtainReport(false, 5*time.Second)
	if err != nil || report.Origin != "app" {
		t.Fatalf("status = %+v, %v; want it from the app", report, err)
	}
	before, _ := counting.counts()
	report, err = obtainReport(true, 5*time.Second)
	if err != nil || report.Origin != "app" {
		t.Fatalf("refresh = %+v, %v; want it from the app", report, err)
	}
	if after, _ := counting.counts(); after <= before {
		t.Errorf("a refresh did not collect again (%d, then %d)", before, after)
	}
}
