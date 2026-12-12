package notify

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/insights"
	"github.com/yutat23/usagebat/internal/status"
)

func TestRecoveryAndSmartAlerts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	e := newAt(path)
	now := time.Now()
	reset := now.Add(-time.Minute)
	if err := e.Watch("cx", "5h", reset.Unix()); err != nil {
		t.Fatal(err)
	}
	e = newAt(path)
	left := 53.0
	r := status.Report{Accounts: []status.Account{{ID: "cx", UpdatedAt: &now, Limits: []status.Limit{{Window: "5h", Known: true, RemainingPercent: &left, ResetsAt: &reset}}}}}
	var plans []insights.Plan
	prefs := config.Planner{Spike: true, Forecast: true, Weekly: true}
	due := func() []Event { return e.DuePlanner(r, plans, prefs, i18n.New("ja"), now) }
	if len(due()) != 0 {
		t.Fatal("clock alone caused recovery")
	}
	reset = now.Add(5 * time.Hour)
	left = 0
	if len(due()) != 0 {
		t.Fatal("empty reading caused recovery")
	}
	left = 80
	if len(due()) != 1 || len(due()) != 1 {
		t.Fatal("must retry until accepted")
	}
	if err := e.Mark(due()[0], now); err != nil {
		t.Fatal(err)
	}
	e = newAt(path)
	if len(due()) != 0 || len(e.Watches()) != 0 {
		t.Fatal("recovery sent twice")
	}
	soon := now.Add(18 * time.Minute)
	plans = []insights.Plan{{Limits: []insights.Estimate{{Spike: 4, RunsOut: &soon}}}}
	if len(due()) != 2 {
		t.Fatal("expected spike and forecast")
	}
	for _, event := range due() {
		if err := e.Mark(event, now); err != nil {
			t.Fatal(err)
		}
	}
	reset = reset.Add(time.Minute)
	if len(due()) != 0 {
		t.Fatal("reset jitter should not repeat alerts")
	}
	reset = reset.Add(5 * time.Hour)
	if len(due()) != 2 {
		t.Fatal("new window should warn again")
	}
}
