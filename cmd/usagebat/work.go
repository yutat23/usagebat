package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/yutat23/usagebat/internal/insights"
	"github.com/yutat23/usagebat/internal/status"
)

// Work records contain only the selected account's reported limits. They
// survive restarts independently of periodic sampling and transcript access.
type workLog struct{ mu sync.Mutex }
type task struct {
	Title  string         `json:"title"`
	ID     string         `json:"id"`
	Start  time.Time      `json:"start"`
	End    *time.Time     `json:"end,omitempty"`
	Before []status.Limit `json:"before"`
	After  []status.Limit `json:"after,omitempty"`
}

func (l *workLog) update(dir, action, title string, a status.Account, now time.Time) ([]task, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	path := filepath.Join(dir, "work.json")
	jobs := []task{}
	data, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(data, &jobs); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	running := len(jobs) > 0 && jobs[0].End == nil
	switch action {
	case "":
		return jobs, nil
	case "clear":
		jobs = []task{}
	case "cancel":
		if !running {
			return nil, errors.New("no active task")
		}
		jobs = jobs[1:]
	case "start", "stop":
		if !insights.Fresh(a, now) || len(a.Limits) == 0 {
			return nil, errors.New("refresh this account first")
		}
		if action == "start" {
			title = strings.TrimSpace(title)
			if running || title == "" || len([]rune(title)) > 80 {
				return nil, errors.New("invalid task")
			}
			jobs = append([]task{{Title: title, ID: a.ID, Start: now, Before: a.Limits}}, jobs[:min(len(jobs), 199)]...)
		} else {
			if !running || jobs[0].ID != a.ID {
				return nil, errors.New("wrong task")
			}
			jobs[0].End = &now
			jobs[0].After = a.Limits
		}
	default:
		return nil, errors.New("invalid action")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	data, err = json.Marshal(jobs)
	if err != nil {
		return nil, err
	}
	if err = os.WriteFile(path+".tmp", data, 0600); err != nil {
		return nil, err
	}
	return jobs, os.Rename(path+".tmp", path)
}
