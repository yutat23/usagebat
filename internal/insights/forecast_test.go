package insights

import (
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/history"
	"github.com/yutat23/usagebat/internal/status"
)

func TestEstimateUsesOneContinuousWindow(t *testing.T) {
	now := time.Date(2026, 12, 12, 14, 0, 0, 0, time.Local)
	reset := now.Add(80 * time.Minute)
	left := 18.0
	r := status.Report{Accounts: []status.Account{{ID: "codex:work", UpdatedAt: &now, Limits: []status.Limit{{Known: true, Window: "5h", RemainingPercent: &left, ResetsAt: &reset}}}}}
	var samples []history.Sample
	for i := 30; i >= 0; i -= 5 {
		at := now.Add(-time.Duration(i) * time.Minute).Unix()
		samples = append(samples, history.Sample{At: at, Entries: []history.Entry{{Source: "codex:work", Window: "5h", Remaining: left + float64(i)*.4, Reset: reset.Unix(), Observed: at}}})
	}
	run := func(d time.Duration) Plan { return Recommend(r, samples, now, d, 127)[0] }
	p := run(time.Hour)
	if p.Result != "short" || p.Limits[0].RunsOut == nil || p.Limits[0].RunsOut.Sub(now) != 45*time.Minute || run(30*time.Minute).Result != "fits" {
		t.Fatalf("forecast %+v", p)
	}
	r.Accounts[0].Limits = append(r.Accounts[0].Limits, status.Limit{Window: "weekly"})
	if run(30*time.Minute).Result != "unknown" || run(time.Hour).Result != "short" {
		t.Fatal("must check all limits")
	}
	r.Accounts[0].Limits = r.Accounts[0].Limits[:1]
	old := samples[4].Entries[0]
	for _, bad := range []history.Entry{
		{Source: old.Source, Window: old.Window, Observed: old.Observed, Remaining: 22, Reset: reset.Unix() - 18000},
		{Source: old.Source, Window: old.Window, Observed: old.Observed, Remaining: 1, Reset: reset.Unix()},
		{Source: old.Source, Window: old.Window, Remaining: 22},
	} {
		samples[4].Entries[0] = bad
		if run(time.Hour).Result != "unknown" {
			t.Error("accepted old window or legacy sample")
		}
	}
	samples[4].Entries[0] = old
	for i := range samples {
		samples[i].Entries[0].Observed = now.Unix()
	}
	if run(time.Hour).Result != "unknown" {
		t.Error("cache repeats are not fresh evidence")
	}
}
func TestPaceAndSpike(t *testing.T) {
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.Local)
	reset := time.Date(2026, 12, 14, 0, 0, 0, 0, time.Local)
	b := weekly(now, reset, 40, 62)
	if b == nil || b.Days != 2.5 || b.Target != 50 || b.PerDay != 16 {
		t.Fatal(b)
	}
	if weekly(reset.Add(-time.Hour), reset, 40, 62) != nil {
		t.Fatal("no workday remaining")
	}
	var ss []history.Sample
	for i := 60; i >= 0; i -= 5 {
		at := now.Unix() - int64(i*60)
		ss = append(ss, history.Sample{At: at, Entries: []history.Entry{{Source: "s", Window: "5h", Remaining: 50 + float64(min(15, i))*.6 + float64(max(i-15, 0))*.1, Observed: at, Reset: reset.Unix()}}})
	}
	e := Estimate{Window: "5h"}
	estimate(&e, ss, "s", now.Unix(), reset.Unix(), 50)
	if e.Spike != 6 {
		t.Fatalf("spike %+v", e)
	}
}
