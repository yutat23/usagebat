package notify

import (
	"fmt"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/insights"
	"github.com/yutat23/usagebat/internal/status"
)

func watchKey(id, window string) string { return id + "/" + window }

// Watch pins one request to the current window. A failed save must not
// leave a different subscription in memory from the one on disk.
func (e *Engine) Watch(id, window string, reset int64) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.state.Watches == nil {
		e.state.Watches = map[string]int64{}
	}
	key := watchKey(id, window)
	old := e.state.Watches[key]
	if reset == 0 {
		delete(e.state.Watches, key)
	} else {
		e.state.Watches[key] = reset
	}
	if err := e.save(); err != nil {
		if old == 0 {
			delete(e.state.Watches, key)
		} else {
			e.state.Watches[key] = old
		}
		return err
	}
	return nil
}

func (e *Engine) Watches() map[string]int64 {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]int64{}
	for k, v := range e.state.Watches {
		out[k] = v
	}
	return out
}

// DuePlanner is evaluated on complete collections only. A wall clock
// passing the old reset does not by itself prove that quota has returned.
func (e *Engine) DuePlanner(r status.Report, plans []insights.Plan, pref config.Planner, p i18n.Printer, now time.Time) []Event {
	e.mu.Lock()
	defer e.mu.Unlock()
	var out []Event
	for i, a := range r.Accounts {
		if !insights.Fresh(a, now) {
			continue
		}
		for j, l := range a.Limits {
			if !l.Known || l.RemainingPercent == nil || l.ResetsAt == nil || !l.ResetsAt.After(now) || *l.RemainingPercent <= 0 {
				continue
			}
			key := watchKey(a.ID, l.Window)
			title := a.Name + " · " + l.Window
			if at := e.state.Watches[key]; at > 0 && a.UpdatedAt.Unix() >= at && l.ResetsAt.Unix() > at+300 {
				out = append(out, Event{Title: title, Body: fmt.Sprintf(p.T("quotaBack"), *l.RemainingPercent), key: "back/" + key, watch: key, watchedAt: at})
			}
			if i >= len(plans) || j >= len(plans[i].Limits) {
				continue
			}
			f := plans[i].Limits[j]
			add := func(kind, body string) {
				k := kind + "/" + key
				if prev, ok := e.state.Sent[k]; ok && !windowRolledOver(prev, *l.ResetsAt) {
					return
				}
				out = append(out, Event{Title: title, Body: body, key: k, windowResetsAt: *l.ResetsAt})
			}
			if pref.Forecast && f.RunsOut != nil && f.RunsOut.After(now) && f.RunsOut.Sub(now) <= 30*time.Minute {
				add("soon", fmt.Sprintf(p.T("quotaSoon"), f.RunsOut.Local().Format("15:04")))
			}
			if pref.Spike && f.Spike >= 3 {
				add("spike", fmt.Sprintf(p.T("quotaSpike"), f.Spike))
			}
			if b := f.Weekly; b != nil && pref.Weekly && b.Target-*l.RemainingPercent >= 10 {
				add("pace", fmt.Sprintf(p.T("quotaPace"), *l.RemainingPercent, b.PerDay))
			}
		}
	}
	return out
}
