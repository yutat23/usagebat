// Package insights derives local estimates without changing reported quotas.
package insights

import (
	"math"
	"time"

	"github.com/yutat23/usagebat/internal/history"
	"github.com/yutat23/usagebat/internal/status"
)

type Plan struct {
	ID     string     `json:"id"`
	Name   string     `json:"name"`
	Result string     `json:"result"` // fits, short or unknown
	Limits []Estimate `json:"limits"`
}
type Estimate struct {
	Window  string     `json:"window"`
	Rate    float64    `json:"pointsPerHour,omitempty"`
	Minutes int        `json:"minutes,omitempty"`
	Drop    float64    `json:"drop,omitempty"`
	RunsOut *time.Time `json:"runsOut,omitempty"`
	Spike   float64    `json:"spike,omitempty"`
	Weekly  *Budget    `json:"weekly,omitempty"`
}
type Budget struct {
	Target float64 `json:"target"`
	PerDay float64 `json:"perDay"`
	Days   float64 `json:"days"`
}

func Fresh(a status.Account, now time.Time) bool {
	return a.Error == "" && !a.Pending && a.UpdatedAt != nil && !a.UpdatedAt.After(now.Add(time.Minute)) && now.Sub(*a.UpdatedAt) <= 15*time.Minute
}

// Recommend checks every known constraint. A quiet history is not evidence
// that a new job can run forever. Never extrapolate beyond a reset.
func Recommend(r status.Report, samples []history.Sample, now time.Time, d time.Duration, days int) []Plan {
	plans := []Plan{}
	for _, a := range r.Accounts {
		p := Plan{ID: a.ID, Name: a.Name, Result: "fits", Limits: []Estimate{}}
		fresh := Fresh(a, now)
		if !fresh || len(a.Limits) == 0 {
			p.Result = "unknown"
		}
		for _, l := range a.Limits {
			e, verdict := assess(a, l, samples, now, d, days)
			if verdict == "short" || p.Result == "fits" {
				p.Result = verdict
			}
			p.Limits = append(p.Limits, e)
		}
		plans = append(plans, p)
	}
	return plans
}

func round(x float64) float64 { return math.Round(x*10) / 10 }

// Use distinct observation times, not the refreshes which cached them.
// Require at least three readings covering 20-35 minutes in one window.
func estimate(e *Estimate, samples []history.Sample, id string, at, reset int64, left float64) {
	prev, remaining := at, left
	var recent, baseline float64
	var recentSecs, baseSecs int64
	n := 1
	for i := len(samples) - 1; i >= 0; i-- {
		s := samples[i]
		if at-s.At > 65*60 {
			break
		}
		for _, v := range s.Entries {
			if v.Source != id || string(v.Window) != e.Window {
				continue
			}
			t := v.Observed
			if t >= prev {
				continue
			}
			if v.Observed > s.At+60 || s.At-v.Observed > 15*60 {
				return
			}
			age := at - t
			if t == 0 || age > 65*60 || prev-t > 16*60 || v.Reset == 0 || math.Abs(float64(v.Reset-reset)) > 120 || v.Remaining+0.06 < remaining || v.Remaining > 100 || v.Remaining < 0 {
				return
			}
			n++
			diff := v.Remaining - left
			if age >= 12*60 && age <= 18*60 {
				recent = diff
				recentSecs = age
			}
			if age >= 20*60 && age <= 35*60 && n >= 3 && diff >= 0.1 {
				e.Minutes = int(math.Round(float64(age) / 60))
				e.Drop = round(diff)
				e.Rate = round(diff * 3600 / float64(age))
			}
			if age >= 50*60 && recentSecs > 0 {
				baseline = diff - recent
				baseSecs = age - recentSecs
				if recent >= 3 && baseline > 0 {
					ratio := (recent / float64(recentSecs)) / (baseline / float64(baseSecs))
					if ratio >= 3 {
						e.Spike = round(ratio)
					}
				}
				return
			}
			prev, remaining = t, v.Remaining
		}
	}
}

// Count fractions of local calendar days rather than assuming every day
// lasts 24 hours. This also handles resets in the middle of a working day.
func weekly(now, reset time.Time, left float64, mask int) *Budget {
	if reset.After(now.AddDate(0, 0, 7).Add(2*time.Minute)) || mask <= 0 {
		return nil
	}
	now = now.In(reset.Location())
	var days, total float64
	for t := reset.AddDate(0, 0, -7); t.Before(reset); {
		midnight := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
		next := midnight.AddDate(0, 0, 1)
		end := next
		if end.After(reset) {
			end = reset
		}
		if mask&(1<<t.Weekday()) != 0 {
			length := float64(next.Sub(midnight))
			total += float64(end.Sub(t)) / length
			start := t
			if start.Before(now) {
				start = now
			}
			if end.After(start) {
				days += float64(end.Sub(start)) / length
			}
		}
		t = end
	}
	if days <= 0 || total <= 0 {
		return nil
	}
	return &Budget{Target: round(100 * days / total), PerDay: round(min(left, left/days)), Days: round(days)}
}

func assess(a status.Account, l status.Limit, samples []history.Sample, now time.Time, d time.Duration, days int) (Estimate, string) {
	e := Estimate{Window: l.Window}
	if !Fresh(a, now) || !l.Known || l.RemainingPercent == nil || l.ResetsAt != nil && !l.ResetsAt.After(now) {
		return e, "unknown"
	}
	left := *l.RemainingPercent
	if l.ResetsAt != nil && l.Window == "weekly" {
		e.Weekly = weekly(now, l.ResetsAt.Local(), left, days)
	}
	if left <= 0 {
		return e, "short"
	}
	if l.ResetsAt == nil {
		return e, "unknown"
	}
	estimate(&e, samples, a.ID, a.UpdatedAt.Unix(), l.ResetsAt.Unix(), left)
	if e.Rate <= 0 {
		return e, "unknown"
	}
	end := now.Add(d)
	minutes := left * 60 / e.Rate
	if minutes < l.ResetsAt.Sub(*a.UpdatedAt).Minutes() {
		at := a.UpdatedAt.Add(time.Duration(minutes * float64(time.Minute)))
		if !at.After(now) {
			// A cached reading can outlive the projection it supported.
			e.Rate = 0
			return e, "unknown"
		}
		e.RunsOut = &at
		if !at.After(end) {
			return e, "short"
		}
	}
	if l.ResetsAt.Before(end) {
		return e, "unknown"
	}
	return e, "fits"
}
