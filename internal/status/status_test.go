package status

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func percent(v float64) *float64 { return &v }

func sample(now time.Time) Report {
	resets := now.Add(119 * time.Minute)
	return Report{Version: SchemaVersion, App: "usagebat 0.7.0", UpdatedAt: now.Add(-30 * time.Second),
		Accounts: []Account{
			{ID: "claude-code", Service: "claude-code", ServiceName: "Claude Code", Name: "Claude Code",
				Limits: []Limit{{Window: "5h", Known: true, RemainingPercent: percent(62), UsedPercent: percent(38), ResetsAt: &resets}}},
			{ID: "codex:work", Service: "codex", ServiceName: "Codex", Name: "Codex · Work",
				Limits:       []Limit{{Window: "weekly"}},
				BankedResets: &BankedResets{Available: 2}},
			{ID: "cursor", Service: "cursor", ServiceName: "Cursor", Name: "Cursor", Error: "not logged in"},
		}}
}

func TestReportSurvivesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	if _, err := Read(path); !errors.Is(err, ErrNoReport) {
		t.Fatalf("missing file: err = %v, want ErrNoReport", err)
	}
	now := time.Now().Truncate(time.Second)
	want := sample(now)
	want.Origin = "app"
	if err := Write(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Origin != "" {
		t.Errorf("origin %q was stored; it describes a copy, not the report", got.Origin)
	}
	if len(got.Accounts) != 3 || *got.Accounts[0].Limits[0].RemainingPercent != 62 ||
		!got.Accounts[0].Limits[0].ResetsAt.Equal(*want.Accounts[0].Limits[0].ResetsAt) {
		t.Fatalf("read back %+v", got)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("report mode = %v, want private to its owner", fi.Mode().Perm())
		}
	}
}

func TestANewerReportIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	os.WriteFile(path, []byte(`{"version": 99}`), 0o600)
	if _, err := Read(path); err == nil {
		t.Fatal("a report from a newer layout was read as if it were this one")
	}
}

func TestFilterMatchesServicesAliasesAndAccounts(t *testing.T) {
	r := sample(time.Now())
	for names, want := range map[string]int{
		"":                  3,
		"claude":            1,
		"codex":             1,
		"codex:work":        1,
		"gemini":            0,
		"claude,cursor":     2,
		"claude-code,codex": 2,
	} {
		var list []string
		if names != "" {
			list = strings.Split(names, ",")
		}
		if got := len(r.Filter(list).Accounts); got != want {
			t.Errorf("filter %q kept %d accounts, want %d", names, got, want)
		}
	}
}

func TestTextNamesEveryLimitWithAbsoluteTimes(t *testing.T) {
	now := time.Now()
	var b strings.Builder
	if err := WriteText(&b, sample(now), now); err != nil {
		t.Fatal(err)
	}
	text := b.String()
	for _, want := range []string{
		"usagebat 0.7.0 · as of", "(just now)",
		"Claude Code [claude-code]", "5h        62% left  resets ", "(in 1h59m)",
		"Codex · Work [codex:work]", "weekly    unknown", "banked resets: 2",
		"Cursor [cursor]", "error: not logged in",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text is missing %q:\n%s", want, text)
		}
	}
}

func TestSpan(t *testing.T) {
	for d, want := range map[time.Duration]string{
		39 * time.Minute:                "39m",
		119 * time.Minute:               "1h59m",
		71*time.Hour + 2*time.Minute:    "2d23h",
		30 * time.Second:                "1m",
		24 * time.Hour:                  "1d0h",
		59*time.Minute + 50*time.Second: "1h0m",
	} {
		if got := span(d); got != want {
			t.Errorf("span(%v) = %q, want %q", d, got, want)
		}
	}
}

// shortSocket is a socket path short enough for macOS, whose limit is about
// a hundred bytes; t.TempDir() can be longer.
func shortSocket(t *testing.T) string {
	dir, err := os.MkdirTemp("", "ub")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "c.sock")
}

func TestTheSocketAnswersItsCommands(t *testing.T) {
	path := shortSocket(t)
	if _, err := Ask(path, CommandStatus, time.Second); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("nobody listening: err = %v, want ErrNotRunning", err)
	}
	ln, err := Listen(path)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var asked []string
	go Serve(ln, func(command string) Answer {
		asked = append(asked, command)
		r := sample(time.Now())
		return Answer{Report: &r}
	})

	answer, err := Ask(path, CommandRefresh, 2*time.Second)
	if err != nil || answer.Report == nil || len(answer.Report.Accounts) != 3 {
		t.Fatalf("refresh: %+v, %v", answer, err)
	}
	answer, err = Ask(path, "quit", 2*time.Second)
	if err != nil || answer.Error == "" || answer.Report != nil {
		t.Fatalf("unknown command answered %+v, %v", answer, err)
	}
	if len(asked) != 1 || asked[0] != CommandRefresh {
		t.Errorf("handler saw %v; an unknown command must not reach it", asked)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm()&0o077 != 0 {
			t.Errorf("socket mode = %v, want private to its owner", fi.Mode().Perm())
		}
	}
	if _, err := Listen(path); err == nil {
		t.Error("a second app took over a socket that is still answering")
	}
}

// A socket left by an app that exited without closing it is reclaimed.
func TestAStaleSocketIsReclaimed(t *testing.T) {
	path := shortSocket(t)
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	// Close without unlinking, the way a crash leaves it.
	if ul, ok := ln.(*net.UnixListener); ok {
		ul.SetUnlinkOnClose(false)
	}
	ln.Close()
	if _, err := os.Stat(path); err != nil {
		t.Skip("the platform removed the socket on close")
	}
	again, err := Listen(path)
	if err != nil {
		t.Fatalf("stale socket was not reclaimed: %v", err)
	}
	again.Close()
}
