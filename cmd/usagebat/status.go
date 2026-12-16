package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"math"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/status"
	"github.com/yutat23/usagebat/internal/version"
)

// usagebat stands between programs and the services it reads: a script or a
// coding agent asks it how much is left instead of running each CLI itself.
// The running app keeps its latest report in a file and answers on a local
// socket; "usagebat status" asks it, and collects on its own only when the
// app is not there.

// statusReport turns a snapshot into the report programs read, in the
// user's service order.
func statusReport(cfg *config.Config, snap *model.Snapshot, now time.Time) status.Report {
	report := status.Report{Version: status.SchemaVersion, App: "usagebat " + version.String(), Accounts: []status.Account{}}
	if snap == nil {
		return report
	}
	report.UpdatedAt = snap.UpdatedAt
	rank := map[string]int{}
	for i, family := range cfg.Services() {
		rank[family] = i
	}
	sources := append([]model.SourceStatus(nil), snap.Sources...)
	sort.SliceStable(sources, func(i, j int) bool {
		return rank[sourceFamily(sources[i].ID)] < rank[sourceFamily(sources[j].ID)]
	})
	// The text is for programs and agents, so it does not follow the menu's
	// language.
	english := i18n.New(i18n.EN)
	for _, src := range sources {
		family := sourceFamily(src.ID)
		account := status.Account{
			ID: src.ID, Service: family, ServiceName: serviceName(family), Name: src.Name,
			Switcher: src.Switcher, Pending: src.Pending, Error: src.Err, Limits: []status.Limit{},
		}
		if src.Switcher != "" {
			account.SwitcherShort = src.Short
		}
		if account.Name == "" {
			account.Name = account.ServiceName
		}
		if src.Note != "" {
			account.Note = english.TranslateNote(src.Note)
		}
		if !src.UpdatedAt.IsZero() {
			at := src.UpdatedAt
			account.UpdatedAt = &at
		}
		for _, w := range model.AllWindows {
			st, ok := src.Windows[w]
			if !ok {
				continue
			}
			limit := status.Limit{Window: string(w), Known: st.Known}
			if st.Known {
				left, used := round1(st.RemainingPercent()), round1(st.UsedPercent)
				limit.RemainingPercent, limit.UsedPercent = &left, &used
			}
			if !st.ResetsAt.IsZero() {
				at := st.ResetsAt
				limit.ResetsAt = &at
			}
			account.Limits = append(account.Limits, limit)
		}
		if resets := src.RateLimitResets; resets != nil {
			account.BankedResets = &status.BankedResets{Available: resets.AvailableCount}
			if at := earliestResetExpiry(resets.Credits, now); !at.IsZero() {
				account.BankedResets.EarliestExpiry = &at
			}
		}
		report.Accounts = append(report.Accounts, account)
	}
	return report
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }

// publishStatus writes the report of a finished collection for programs to
// read. Like the history, it must never get in the way of the tray.
func (a *app) publishStatus(cfg *config.Config, snap *model.Snapshot, now time.Time) {
	path, err := status.FilePath()
	if err != nil {
		return
	}
	if err := status.Write(path, statusReport(cfg, snap, now)); err != nil {
		log.Printf("status file: %v", err)
	}
}

// serveStatus answers "usagebat status" from the running app. Failing to
// claim the socket only costs the command its fastest path.
func (a *app) serveStatus() {
	path, err := status.SocketPath()
	if err != nil {
		return
	}
	ln, err := status.Listen(path)
	if err != nil {
		log.Printf("status socket: %v", err)
		return
	}
	status.Serve(ln, a.answerStatus)
}

// firstCollectionWait bounds how long a question asked just after launch
// waits for the first readings.
const firstCollectionWait = 30 * time.Second

func (a *app) answerStatus(command string) status.Answer {
	var err error
	if command == status.CommandRefresh {
		err = a.refreshAndWait()
	} else {
		deadline := time.Now().Add(firstCollectionWait)
		for a.collections.Load() == 0 && time.Now().Before(deadline) {
			time.Sleep(50 * time.Millisecond)
		}
	}
	report := statusReport(a.currentConfig(), a.snap.Load(), time.Now())
	answer := status.Answer{Report: &report}
	if err != nil {
		answer.Error = err.Error()
	}
	return answer
}

// stringList is a flag that can be given more than once, or as a list.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			*s = append(*s, part)
		}
	}
	return nil
}

// runStatus is "usagebat status": print how much is left, from the running
// app if there is one. It returns the exit code.
func runStatus(args []string) int {
	flags := flag.NewFlagSet("status", flag.ContinueOnError)
	asJSON := flags.Bool("json", false, "print the report as JSON")
	refresh := flags.Bool("refresh", false, "read every service again instead of returning the latest figures")
	timeout := flags.Duration("timeout", 60*time.Second, "how long to wait for figures")
	var only stringList
	flags.Var(&only, "service", "only this service or account: claude, codex, cursor, gemini, or an id such as codex:work (repeatable)")
	flags.Usage = func() {
		fmt.Fprintf(flags.Output(), "Usage: usagebat status [options] [service...]\n\n"+
			"Prints the remaining usage of every account usagebat reads. It asks the\n"+
			"running app, and reads the services itself only when the app is not running.\n\n")
		flags.PrintDefaults()
	}
	// Options may follow the service names as well as precede them:
	// "usagebat status codex --json" is how it tends to get typed.
	for {
		if err := flags.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		if flags.NArg() == 0 {
			break
		}
		_ = only.Set(flags.Arg(0))
		args = flags.Args()[1:]
	}

	report, err := obtainReport(*refresh, *timeout)
	if err != nil {
		fmt.Fprintln(os.Stderr, "usagebat: "+err.Error())
		return 1
	}
	report = report.Filter(only)
	if len(only) > 0 && len(report.Accounts) == 0 {
		fmt.Fprintf(os.Stderr, "usagebat: no account matches %s\n", strings.Join(only, ", "))
		return 1
	}
	if *asJSON {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		err = encoder.Encode(report)
	} else {
		err = status.WriteText(os.Stdout, report, time.Now())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "usagebat: "+err.Error())
		return 1
	}
	return 0
}

// obtainReport asks the running app, then falls back to the report it left
// on disk if that is recent, then collects here.
func obtainReport(refresh bool, timeout time.Duration) (status.Report, error) {
	command := status.CommandStatus
	if refresh {
		command = status.CommandRefresh
	}
	if socket, err := status.SocketPath(); err == nil {
		answer, err := status.Ask(socket, command, timeout)
		switch {
		case err == nil && answer.Report != nil:
			if answer.Error != "" {
				fmt.Fprintln(os.Stderr, "usagebat: "+answer.Error)
			}
			report := *answer.Report
			report.Origin = "app"
			return report, nil
		case err == nil:
			return status.Report{}, errors.New(answer.Error)
		case !errors.Is(err, status.ErrNotRunning):
			fmt.Fprintln(os.Stderr, "usagebat: "+err.Error())
		}
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "usagebat: config: %v (using defaults)\n", err)
	}
	file, fileErr := status.FilePath()
	if !refresh && fileErr == nil {
		if report, err := status.Read(file); err == nil && time.Since(report.UpdatedAt) <= staleAfter(cfg) {
			report.Origin = "file"
			return report, nil
		}
	}

	report := collectReport(cfg)
	if fileErr == nil {
		if err := status.Write(file, report); err != nil {
			fmt.Fprintln(os.Stderr, "usagebat: saving the report: "+err.Error())
		}
	}
	report.Origin = "direct"
	return report, nil
}

// staleAfter is how old the app's last report may be before it is not
// worth returning: a few of its refreshes, and never under five minutes.
func staleAfter(cfg *config.Config) time.Duration {
	age := 3 * time.Duration(cfg.RefreshSeconds) * time.Second
	if age < 5*time.Minute {
		age = 5 * time.Minute
	}
	return age
}

// collectReport reads every service once, the way the app would.
func collectReport(cfg *config.Config) status.Report {
	a := &app{cfg: cfg}
	a.rebuild()
	now := time.Now()
	snap := &model.Snapshot{UpdatedAt: now, Sources: collectSources(a.providers, now, nil, nil)}
	return statusReport(cfg, snap, now)
}
