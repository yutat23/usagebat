package codex

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
)

// writeRollout creates a session log under home for the given date.
func writeRollout(t *testing.T, home, date, name string, lines ...string) string {
	t.Helper()
	parts := []string{home, "sessions", date[:4], date[5:7], date[8:10]}
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	var body string
	for _, l := range lines {
		body += l + "\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// tokenCount builds the event shape Codex actually writes.
func tokenCount(ts string, primary, secondary string) string {
	sec := "null"
	if secondary != "" {
		sec = secondary
	}
	return `{"timestamp":"` + ts + `","type":"event_msg","payload":{` +
		`"type":"token_count",` +
		`"info":{"total_token_usage":{"input_tokens":1000,"cached_input_tokens":800,` +
		`"cache_write_input_tokens":10,"output_tokens":50,"total_tokens":1060}},` +
		`"rate_limits":{"limit_id":"codex","primary":` + primary + `,"secondary":` + sec +
		`,"plan_type":"team"}}}`
}

func jsonBucket(usedPercent float64, windowMinutes int, resetsAt int64) string {
	return fmt.Sprintf(`{"used_percent":%g,"window_minutes":%d,"resets_at":%d}`,
		usedPercent, windowMinutes, resetsAt)
}

// newProvider builds the single provider for one explicit home.
func newProvider(t *testing.T, home string) *Provider {
	t.Helper()
	ps := Providers(&config.Codex{Enabled: true, Profiles: []config.Profile{{Path: home}}})
	if len(ps) != 1 {
		t.Fatalf("got %d providers, want 1", len(ps))
	}
	// Unit tests below exercise the rollout compatibility path. Live app-server
	// parsing has focused tests of its own.
	ps[0].live = nil
	return ps[0]
}

func TestWindowMappingByPeriodLength(t *testing.T) {
	home := t.TempDir()
	reset := time.Now().Add(2 * time.Hour).Unix()
	writeRollout(t, home, "2026-08-02", "rollout-a.jsonl",
		tokenCount("2026-08-02T05:00:00.000Z",
			jsonBucket(40, 300, reset),    // 5h
			jsonBucket(25, 10080, reset)), // weekly
	)

	st := newProvider(t, home).Collect(time.Now())
	if st.Err != "" {
		t.Fatalf("unexpected error: %s", st.Err)
	}
	if got := st.Windows[model.Window5h]; !got.Known || got.UsedPercent != 40 {
		t.Errorf("5h = %+v", got)
	}
	if got := st.Windows[model.WindowWeekly]; !got.Known || got.UsedPercent != 25 {
		t.Errorf("weekly = %+v", got)
	}
	if _, ok := st.Windows[model.WindowMonthly]; ok {
		t.Errorf("monthly should be absent when Codex reports no such bucket")
	}
}

func TestMonthlyWindowFromLongPeriod(t *testing.T) {
	home := t.TempDir()
	// 43800 minutes is the ~30.4 day bucket seen on team plans.
	writeRollout(t, home, "2026-08-02", "rollout-a.jsonl",
		tokenCount("2026-08-02T05:00:00.000Z", jsonBucket(0, 43800, 1788229667), ""))

	st := newProvider(t, home).Collect(time.Date(2026, 8, 2, 6, 0, 0, 0, time.UTC))
	got, ok := st.Windows[model.WindowMonthly]
	if !ok || !got.Known {
		t.Fatalf("monthly missing: %+v (%s)", st.Windows, st.Err)
	}
	if want := time.Unix(1788229667, 0); !got.ResetsAt.Equal(want) {
		t.Errorf("ResetsAt = %v, want %v", got.ResetsAt, want)
	}
}

func TestNewestEventWins(t *testing.T) {
	home := t.TempDir()
	reset := time.Now().Add(time.Hour).Unix()
	// Two events in one file: the later one is the current state.
	writeRollout(t, home, "2026-08-02", "rollout-a.jsonl",
		tokenCount("2026-08-02T05:00:00.000Z", jsonBucket(10, 300, reset), ""),
		`{"timestamp":"2026-08-02T05:30:00.000Z","type":"response_item","payload":{"type":"message"}}`,
		tokenCount("2026-08-02T06:00:00.000Z", jsonBucket(72, 300, reset), ""),
	)

	st := newProvider(t, home).Collect(time.Now())
	if got := st.Windows[model.Window5h]; got.UsedPercent != 72 {
		t.Errorf("used = %v, want the newest event's 72", got.UsedPercent)
	}
}

func TestEachHomeStaysItsOwnSource(t *testing.T) {
	work, personal := t.TempDir(), t.TempDir()
	reset := time.Now().Add(time.Hour).Unix()
	writeRollout(t, work, "2026-07-01", "rollout-work.jsonl",
		tokenCount("2026-07-01T05:00:00.000Z", jsonBucket(5, 300, reset), ""))
	writeRollout(t, personal, "2026-08-02", "rollout-personal.jsonl",
		tokenCount("2026-08-02T05:00:00.000Z", jsonBucket(88, 300, reset), ""))

	ps := Providers(&config.Codex{Enabled: true, Profiles: []config.Profile{{Path: work}, {Path: personal}}})
	if len(ps) != 2 {
		t.Fatalf("got %d providers, want one per home", len(ps))
	}

	// Separate homes are separate accounts. Merging them would report one
	// account's quota under the other's name.
	got := map[string]float64{}
	names := map[string]bool{}
	ids := map[string]bool{}
	for _, p := range ps {
		p.live = nil
		st := p.Collect(time.Now())
		got[st.Name] = st.Windows[model.Window5h].UsedPercent
		names[st.Name] = true
		ids[st.ID] = true
	}
	if len(names) != 2 || len(ids) != 2 {
		t.Fatalf("sources are not distinguishable: names=%v ids=%v", names, ids)
	}
	var used []float64
	for _, v := range got {
		used = append(used, v)
	}
	if !(contains(used, 5) && contains(used, 88)) {
		t.Errorf("got %v, want both 5 and 88 reported separately", got)
	}
}

func TestTildeProfilesResolveAsSeparateAccounts(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	reset := time.Now().Add(time.Hour).Unix()
	for _, name := range []string{".codex-w", ".codex-p"} {
		writeRollout(t, filepath.Join(home, name), "2026-08-06", "rollout.jsonl",
			tokenCount("2026-08-06T05:00:00.000Z", jsonBucket(25, 300, reset), ""))
	}
	providers := Providers(&config.Codex{Profiles: []config.Profile{
		{Path: "~/.codex-w", Label: "codex-w", Short: "CW"},
		{Path: "~/.codex-p", Label: "codex-p", Short: "CP"},
	}})
	if len(providers) != 2 {
		t.Fatalf("got %d providers, want both tilde profiles", len(providers))
	}
	if providers[0].Short() != "CW" || providers[1].Short() != "CP" {
		t.Fatalf("short names = %q, %q", providers[0].Short(), providers[1].Short())
	}
}

func contains(xs []float64, want float64) bool {
	for _, x := range xs {
		if x == want {
			return true
		}
	}
	return false
}

func TestAutoDoesNotAdoptUnnamedProfiles(t *testing.T) {
	// "auto" must resolve to the standard location only. Picking up a sibling
	// directory the user never named could put another account's quota on the
	// menu bar.
	home := t.TempDir()
	t.Setenv("CODEX_HOME", home)
	writeRollout(t, home, "2026-08-02", "rollout-a.jsonl",
		tokenCount("2026-08-02T05:00:00.000Z", jsonBucket(7, 300, time.Now().Unix()), ""))

	resolved := resolveProfiles(&config.Codex{Profiles: []config.Profile{{Path: "auto"}}})
	if len(resolved) != 1 {
		t.Fatalf("auto resolved to %v, want exactly the configured CODEX_HOME", resolved)
	}
	if got := labelFor(resolved[0].home); got != "Codex" {
		t.Errorf("the default home needs no qualifier, got %q", got)
	}
}

// A named profile is shown under the name the user gave it, not the directory
// hash the path happens to end in.
func TestConfiguredLabelIsUsed(t *testing.T) {
	home := t.TempDir()
	writeRollout(t, home, "2026-08-02", "rollout-a.jsonl",
		tokenCount("2026-08-02T05:00:00.000Z", jsonBucket(7, 300, time.Now().Unix()), ""))

	providers := Providers(&config.Codex{Profiles: []config.Profile{
		{Path: home, Label: "Work", Short: "W"},
	}})
	if len(providers) != 1 {
		t.Fatalf("got %d providers, want one", len(providers))
	}
	if got := providers[0].Collect(time.Now()).Name; got != "Work" {
		t.Errorf("name = %q, want the configured label", got)
	}
	if got := providers[0].Short(); got != "W" {
		t.Errorf("icon abbreviation = %q, want W", got)
	}
}

func TestNoSessionsIsReportedNotFabricated(t *testing.T) {
	st := newProvider(t, t.TempDir()).Collect(time.Now())
	if st.Err == "" {
		t.Fatal("expected an error when no sessions directory exists")
	}
	if len(st.Windows) != 0 {
		t.Errorf("no data must not produce windows: %+v", st.Windows)
	}
}

func TestResetsInSecondsFallback(t *testing.T) {
	home := t.TempDir()
	now := time.Now()
	writeRollout(t, home, "2026-08-02", "rollout-a.jsonl",
		`{"timestamp":"`+now.UTC().Format(time.RFC3339)+`","type":"event_msg","payload":{`+
			`"type":"token_count","info":{},`+
			`"rate_limits":{"primary":{"used_percent":50,"window_minutes":300,`+
			`"resets_in_seconds":3600}}}}`)

	st := newProvider(t, home).Collect(now)
	got := st.Windows[model.Window5h]
	if !got.Known {
		t.Fatalf("5h missing: %s", st.Err)
	}
	if d := got.ResetsAt.Sub(now); d < 59*time.Minute || d > 61*time.Minute {
		t.Errorf("ResetsAt = %v (%v from now), want about an hour out", got.ResetsAt, d)
	}
}

func TestExpiredRolloutIsNotShownAsCurrent(t *testing.T) {
	home := t.TempDir()
	now := time.Now()
	writeRollout(t, home, "2026-08-02", "rollout-a.jsonl",
		tokenCount(now.Add(-2*time.Hour).UTC().Format(time.RFC3339),
			jsonBucket(78, 10080, now.Add(-time.Hour).Unix()), ""))

	st := newProvider(t, home).Collect(now)
	if _, ok := st.Windows[model.WindowWeekly]; ok {
		t.Fatalf("expired weekly snapshot must not be displayed: %+v", st.Windows)
	}
	if st.Err == "" {
		t.Fatal("expired-only data should explain why no limit is displayed")
	}
}

func TestParseLiveRateLimitsUsesCodexSnapshot(t *testing.T) {
	reset5h := time.Now().Add(2 * time.Hour).Unix()
	resetWeek := time.Now().Add(4 * 24 * time.Hour).Unix()
	expires := time.Now().Add(10 * 24 * time.Hour).Unix()
	payload := fmt.Sprintf(`{
		"rateLimits":{"limitId":"other","primary":{"usedPercent":99,"windowDurationMins":300}},
		"rateLimitsByLimitId":{"codex":{"limitId":"codex","planType":"plus",
		"primary":{"usedPercent":6,"windowDurationMins":300,"resetsAt":%d},
		"secondary":{"usedPercent":6,"windowDurationMins":10080,"resetsAt":%d}}},
		"rateLimitResetCredits":{"availableCount":1,"credits":[{"id":"credit-1",
		"status":"available","grantedAt":1783963938,"expiresAt":%d,"title":"Full reset"}]}}`,
		reset5h, resetWeek, expires)

	rl, err := parseLiveRateLimits([]byte(payload))
	if err != nil {
		t.Fatal(err)
	}
	if rl.PlanType != "plus" || rl.Primary.UsedPercent != 6 || rl.Secondary.UsedPercent != 6 {
		t.Fatalf("unexpected live limits: %+v", rl)
	}
	if rl.Primary.WindowMinutes != 300 || rl.Secondary.WindowMinutes != 10080 {
		t.Fatalf("live window durations were not mapped: %+v", rl)
	}
	if rl.RateLimitResets == nil || rl.RateLimitResets.AvailableCount != 1 ||
		len(rl.RateLimitResets.Credits) != 1 ||
		rl.RateLimitResets.Credits[0].ID != "credit-1" ||
		rl.RateLimitResets.Credits[0].ExpiresAt.Unix() != expires {
		t.Fatalf("reset credits were not mapped: %+v", rl.RateLimitResets)
	}
}

// Splitting Codex by profile usually means several directories with the same
// name under different parents. Deriving the source ID from the directory name
// alone collapses them, and two accounts' quotas then aggregate into one
// battery under whichever name was collected last.
func TestHomesSharingADirectoryNameStayDistinct(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work", ".codex")
	personal := filepath.Join(root, "personal", ".codex")
	reset := time.Now().Add(time.Hour).Unix()
	writeRollout(t, work, "2026-07-01", "rollout-work.jsonl",
		tokenCount("2026-07-01T05:00:00.000Z", jsonBucket(5, 300, reset), ""))
	writeRollout(t, personal, "2026-08-02", "rollout-personal.jsonl",
		tokenCount("2026-08-02T05:00:00.000Z", jsonBucket(88, 300, reset), ""))

	ps := Providers(&config.Codex{Enabled: true, Profiles: []config.Profile{{Path: work}, {Path: personal}}})
	if len(ps) != 2 {
		t.Fatalf("got %d providers, want one per home", len(ps))
	}
	if ps[0].ID() == ps[1].ID() {
		t.Fatalf("both homes report the same source ID %q", ps[0].ID())
	}
	for _, p := range ps {
		if !strings.HasPrefix(p.ID(), model.SourceCodex+":") {
			t.Fatalf("ID %q no longer matches the codex family prefix", p.ID())
		}
	}
	// Stable across calls: the ID keys the aggregation, not just the menu.
	if ps[0].ID() != ps[0].ID() {
		t.Fatal("IDs must be stable")
	}
}

// The app server's stderr is read for diagnostics while the process is still
// running, and exec keeps a goroutine of its own appending to that buffer until
// Wait. Run this one under -race.
func TestAppServerStderrIsReadSafely(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stub below is a POSIX shell script")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "codex-stub")
	// Chatty on stderr, then exits without ever answering the RPC, which is the
	// path that reads the buffer.
	script := "#!/bin/sh\nfor i in 1 2 3 4 5 6 7 8; do\n" +
		"  echo \"warning line $i padded out to keep the writer busy\" >&2\n" +
		"done\nexit 3\n"
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	rl, err := liveRateLimits(ctx, bin, dir)
	if err == nil {
		t.Fatalf("expected an error from a stub that never responds, got %+v", rl)
	}
	if !strings.Contains(err.Error(), "warning line") {
		t.Errorf("stderr was not surfaced in the error: %v", err)
	}
}
