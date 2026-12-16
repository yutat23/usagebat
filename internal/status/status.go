// Package status is usagebat's answer to "how much is left?" for programs
// rather than people: a report of every account's limits, the file the
// running app keeps it in, and the local socket that asks the app directly.
//
// The report is meant to be read by scripts and by coding agents checking
// their own headroom, so its shape is versioned and its text form is plain
// English whatever language the menu is in.
package status

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// SchemaVersion is the report layout. A change that removes or renames a
// field bumps it; adding one does not.
const SchemaVersion = 1

// Report is every account usagebat reads, as of one collection.
type Report struct {
	Version int    `json:"version"`
	App     string `json:"app"`
	// UpdatedAt is when the collection behind the report started.
	UpdatedAt time.Time `json:"updatedAt"`
	// Origin says where this copy came from: "app" (asked the running app),
	// "file" (its last report on disk) or "direct" (collected by this
	// command). It is set by whoever hands the report out, not stored.
	Origin   string    `json:"origin,omitempty"`
	Accounts []Account `json:"accounts"`
}

// Account is one signed-in account of one service.
type Account struct {
	Switcher      string `json:"switcher,omitempty"`
	SwitcherShort string `json:"switcherShort,omitempty"`
	// ID is stable across runs: "claude-code", or "codex:work" for a second
	// account. Service is the family it belongs to.
	ID          string `json:"id"`
	Service     string `json:"service"`
	ServiceName string `json:"serviceName"`
	Name        string `json:"name"`
	// UpdatedAt is when this account was last read successfully; it can be
	// older than the report when a read failed and the last figures were
	// kept.
	UpdatedAt *time.Time `json:"updatedAt,omitempty"`
	// Pending is an account still being read for the first time.
	Pending bool    `json:"pending,omitempty"`
	Error   string  `json:"error,omitempty"`
	Note    string  `json:"note,omitempty"`
	Limits  []Limit `json:"limits"`
	// BankedResets are earned Codex resets that can be spent to refill a
	// limit early.
	BankedResets *BankedResets `json:"bankedResets,omitempty"`
}

// Limit is one period of an account's usage limit.
type Limit struct {
	// Window is "5h", "weekly" or "monthly".
	Window string `json:"window"`
	// Known is false when the service gave no figure; the percentages are
	// then absent.
	Known            bool       `json:"known"`
	RemainingPercent *float64   `json:"remainingPercent,omitempty"`
	UsedPercent      *float64   `json:"usedPercent,omitempty"`
	ResetsAt         *time.Time `json:"resetsAt,omitempty"`
}

// BankedResets counts the resets an account can still spend.
type BankedResets struct {
	Available      int        `json:"available"`
	EarliestExpiry *time.Time `json:"earliestExpiry,omitempty"`
}

// Dir is where the report and the socket live: beside the config file.
func Dir() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "usagebat"), nil
}

// FilePath is the report the running app keeps up to date.
func FilePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "status.json"), nil
}

// SocketPath is where the running app listens for questions.
func SocketPath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "control.sock"), nil
}

// Write replaces the report at path. It writes a sibling and renames it over
// the old one, so a reader never sees half a report.
func Write(path string, report Report) error {
	report.Origin = ""
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".status-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// ErrNoReport is a missing report file: the app has never run, or not since
// this version.
var ErrNoReport = errors.New("no saved report")

// Read loads the report at path.
func Read(path string) (Report, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Report{}, ErrNoReport
	}
	if err != nil {
		return Report{}, err
	}
	var report Report
	if err := json.Unmarshal(data, &report); err != nil {
		return Report{}, fmt.Errorf("reading %s: %w", path, err)
	}
	if report.Version > SchemaVersion {
		return Report{}, fmt.Errorf("%s was written by a newer usagebat (report version %d)", path, report.Version)
	}
	return report, nil
}

// Filter keeps the accounts matching any of the given names: a service
// ("codex", or an alias such as "claude"), or an account id ("codex:work").
// No names keeps everything.
func (r Report) Filter(names []string) Report {
	if len(names) == 0 {
		return r
	}
	var kept []Account
	for _, account := range r.Accounts {
		for _, name := range names {
			if account.ID == name || account.Service == ServiceID(name) {
				kept = append(kept, account)
				break
			}
		}
	}
	r.Accounts = kept
	return r
}

// ServiceID resolves the names people and agents are likely to use for a
// service to its id.
func ServiceID(name string) string {
	switch name {
	case "claude", "claude-code", "claudecode", "anthropic":
		return "claude-code"
	case "codex", "openai", "chatgpt":
		return "codex"
	case "cursor", "cursor-agent", "agent":
		return "cursor"
	case "antigravity", "gemini", "agy", "google":
		return "antigravity"
	}
	return name
}
