package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/history"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/insights"
	"github.com/yutat23/usagebat/internal/status"
	"github.com/yutat23/usagebat/internal/tray"
	"github.com/yutat23/usagebat/internal/webui"
)

func (a *app) openPlanner(view string) error {
	url, err := a.settings.Open()
	if err != nil {
		return err
	}
	url = strings.Replace(url, "/?t=", "/planner/"+view+"?t=", 1)
	if view != "dashboard" {
		if err := tray.OpenPanel(url, view == "widget"); err == nil {
			return nil
		}
	}
	return openPath(url)
}

func (a *app) historyRecorder() *history.Recorder {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.recorder
}

func (a *app) plans(r status.Report, now time.Time, d time.Duration) []insights.Plan {
	cfg := a.currentConfig()
	var samples []history.Sample
	if rec := a.historyRecorder(); rec != nil && cfg.HistorySettings().Enabled {
		samples, _ = rec.Recent(now.Add(-90*time.Minute), now)
	}
	return insights.Recommend(r, samples, now, d, cfg.Preferences().Days)
}

func (a *app) plannerHandler() http.Handler {
	mux := http.NewServeMux()
	webui.PlannerViews(mux)
	jsonRoute := func(path string, fn func(*http.Request) (any, error)) {
		mux.HandleFunc(path, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			if r.Method == http.MethodPost {
				if r.Header.Get("X-Usagebat") != "1" || r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host {
					http.Error(w, "forbidden", 403)
					return
				}
				r.Body = http.MaxBytesReader(w, r.Body, 4096)
			}
			result, err := fn(r)
			if err != nil {
				log.Printf("planner: %v", err)
				http.Error(w, "request failed", 400)
				return
			}
			_ = json.NewEncoder(w).Encode(result)
		})
	}
	jsonRoute("GET /planner/data", func(r *http.Request) (any, error) {
		cfg := a.currentConfig()
		now := time.Now()
		minutes, err := strconv.Atoi(r.URL.Query().Get("minutes"))
		if err != nil || minutes < 1 || minutes > 1440 {
			minutes = 120
		}
		report := statusReport(cfg, a.snap.Load(), now)
		prefs := cfg.Preferences()
		dir, err := status.Dir()
		if err != nil {
			return nil, err
		}
		jobs, err := a.journal.update(dir, "", "", status.Account{}, now)
		if err != nil {
			return nil, err
		}
		var watches map[string]int64
		if a.notifier != nil {
			watches = a.notifier.Watches()
		}
		previous := map[string]history.Sample{}
		if rec := a.historyRecorder(); rec != nil && cfg.HistorySettings().Enabled {
			for _, acc := range report.Accounts {
				if acc.Switcher == "inactive" {
					if s := rec.Last(acc.ID, now); s.At > 0 {
						previous[acc.ID] = s
					}
				}
			}
		}
		return object{"lang": i18n.New(cfg.LanguageSetting()).Language(), "report": report, "prefs": prefs, "previous": previous,
			"plans": a.plans(report, now, time.Duration(minutes)*time.Minute), "watches": watches, "jobs": jobs,
			"history": cfg.HistorySettings(), "now": now, "busy": a.collecting.Load()}, nil
	})
	jsonRoute("GET /planner/history", func(r *http.Request) (any, error) {
		rec := a.historyRecorder()
		if rec == nil || !a.currentConfig().HistorySettings().Enabled {
			return []history.Sample{}, nil
		}
		now := time.Now()
		return rec.Load(now.AddDate(0, 0, -30), now)
	})
	jsonRoute("POST /planner/activity", func(r *http.Request) (any, error) {
		if !a.activityMu.TryLock() {
			return nil, errors.New("scan already in progress")
		}
		defer a.activityMu.Unlock()
		roots := map[string]string{}
		a.mu.Lock()
		for _, provider := range a.providers {
			if src, ok := provider.(interface{ ActivityDir() string }); ok {
				roots[provider.ID()] = src.ActivityDir()
			}
		}
		a.mu.Unlock()
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		return insights.ActivitySince(ctx, roots, time.Now().AddDate(0, 0, -7)), nil
	})
	jsonRoute("POST /planner/action", func(r *http.Request) (any, error) {
		var req struct {
			Action, ID, Window, Title string
			Reset                     int64
			Prefs                     json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			return nil, err
		}
		switch req.Action {
		case "refresh":
			return nil, a.refreshAndWait()
		case "preferences":
			// Apply only the changed fields so another open settings page
			// cannot overwrite a newer layout choice with stale preferences.
			return nil, a.change(func(c *config.Config) error {
				prefs := c.Preferences()
				if err := json.Unmarshal(req.Prefs, &prefs); err != nil {
					return err
				}
				return c.SetPlanner(prefs)
			})
		case "settings", "dashboard", "widget", "popup":
			return nil, a.perform(req.Action)
		case "start", "stop":
			if err := a.refreshAndWait(); err != nil {
				return nil, err
			}
		}
		now := time.Now()
		cfg := a.currentConfig()
		report := statusReport(cfg, a.snap.Load(), now)
		var account status.Account
		for _, acc := range report.Accounts {
			if acc.ID == req.ID {
				account = acc
				break
			}
		}
		switch req.Action {
		case "start", "stop", "cancel", "clear":
			dir, err := status.Dir()
			if err != nil {
				return nil, err
			}
			return a.journal.update(dir, req.Action, req.Title, account, now)
		case "watch":
			if a.notifier != nil {
				if req.Reset == 0 {
					return nil, a.notifier.Watch(req.ID, req.Window, 0)
				}
				for _, l := range account.Limits {
					if l.Window == req.Window && l.Known && l.ResetsAt != nil && l.ResetsAt.After(now) && l.ResetsAt.Unix() == req.Reset {
						return nil, a.notifier.Watch(req.ID, l.Window, req.Reset)
					}
				}
			}
		}
		return nil, fmt.Errorf("unavailable planner action %q", req.Action)
	})
	return mux
}
