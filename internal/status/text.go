package status

import (
	"fmt"
	"io"
	"math"
	"strings"
	"time"
)

// WriteText prints the report for a person or an agent to read: one block
// per account, one line per period, with absolute times so the text means
// the same thing whenever it is read.
func WriteText(w io.Writer, r Report, now time.Time) error {
	var b strings.Builder
	header := r.App
	if header == "" {
		header = "usagebat"
	}
	if !r.UpdatedAt.IsZero() {
		header += " · as of " + stamp(r.UpdatedAt) + " (" + ago(now.Sub(r.UpdatedAt)) + ")"
	}
	b.WriteString(header + "\n")
	if len(r.Accounts) == 0 {
		b.WriteString("No accounts are being read.\n")
	}
	for _, account := range r.Accounts {
		b.WriteString("\n" + account.Name)
		if account.ID != "" && account.Name != account.ID {
			b.WriteString(" [" + account.ID + "]")
		}
		b.WriteString("\n")
		if account.Switcher != "" {
			b.WriteString("  Codex Switcher: " + account.Switcher + "\n")
		}
		if account.Pending {
			b.WriteString("  still being read for the first time\n")
		}
		if account.Error != "" {
			b.WriteString("  error: " + account.Error + "\n")
		}
		for _, limit := range account.Limits {
			line := fmt.Sprintf("  %-8s", limit.Window)
			if limit.Known && limit.RemainingPercent != nil {
				line += fmt.Sprintf(" %3.0f%% left", *limit.RemainingPercent)
			} else {
				line += "  unknown"
			}
			if limit.ResetsAt != nil {
				line += "  resets " + stamp(*limit.ResetsAt)
				if d := limit.ResetsAt.Sub(now); d > 0 {
					line += " (in " + span(d) + ")"
				}
			}
			b.WriteString(line + "\n")
		}
		if banked := account.BankedResets; banked != nil {
			line := fmt.Sprintf("  banked resets: %d", banked.Available)
			if banked.EarliestExpiry != nil {
				line += ", earliest expires " + stamp(*banked.EarliestExpiry)
			}
			b.WriteString(line + "\n")
		}
		if account.Note != "" {
			b.WriteString("  note: " + account.Note + "\n")
		}
	}
	_, err := io.WriteString(w, b.String())
	return err
}

// stamp is a local time with its offset, which an agent can compare with
// its own clock without guessing the zone.
func stamp(t time.Time) string { return t.Local().Format("2006-01-02 15:04 -07:00") }

func ago(d time.Duration) string {
	if d < time.Minute {
		return "just now"
	}
	return span(d) + " ago"
}

// span is a duration in the two largest units that matter: 2d23h, 1h59m, 39m.
func span(d time.Duration) string {
	minutes := int(math.Round(d.Minutes()))
	days, hours := minutes/(24*60), minutes/60%24
	switch {
	case days > 0:
		return fmt.Sprintf("%dd%dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh%dm", hours, minutes%60)
	}
	return fmt.Sprintf("%dm", minutes)
}
