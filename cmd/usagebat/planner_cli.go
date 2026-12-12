package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/history"
	"github.com/yutat23/usagebat/internal/insights"
	"github.com/yutat23/usagebat/internal/status"
	"github.com/yutat23/usagebat/internal/version"
)

// Prompts and MCP reads must never trigger another CLI (which might itself
// start this MCP server). Read the last complete status report.
func cachedReport() (status.Report, error) {
	path, err := status.FilePath()
	if err != nil {
		return status.Report{}, err
	}
	r, err := status.Read(path)
	if err != nil || time.Since(r.UpdatedAt) > 15*time.Minute || time.Until(r.UpdatedAt) > time.Minute {
		return status.Report{}, errors.New("no recent report; start usagebat")
	}
	r.Origin = "file"
	return r, nil
}

func recommendations(r status.Report, d time.Duration) ([]insights.Plan, error) {
	prefs := config.Default()
	path, err := config.Path()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err == nil {
		if err = json.Unmarshal(data, prefs); err != nil {
			return nil, err
		}
	}
	now := time.Now()
	var samples []history.Sample
	if prefs.HistorySettings().Enabled {
		samples, err = history.New().Load(now.Add(-90*time.Minute), now)
		if err != nil {
			return nil, err
		}
	}
	return insights.Recommend(r, samples, now, d, prefs.Preferences().Days), nil
}

func runPlanner(args []string) int {
	if args[0] == "prompt" {
		r, err := cachedReport()
		if err != nil {
			return 0
		}
		var parts []string
		for _, a := range r.Filter(args[1:]).Accounts {
			if !insights.Fresh(a, time.Now()) {
				continue
			}
			for _, l := range a.Limits {
				if l.Known && l.RemainingPercent != nil && (l.ResetsAt == nil || l.ResetsAt.After(time.Now())) {
					parts = append(parts, fmt.Sprintf("%s/%s %.0f%%", strings.Map(func(r rune) rune {
						if r < 32 || r == 127 {
							return -1
						}
						return r
					}, a.ID), l.Window, *l.RemainingPercent))
				}
			}
		}
		fmt.Print(strings.Join(parts, " · "))
		return 0
	}
	fs := flag.NewFlagSet("recommend", flag.ContinueOnError)
	d := fs.Duration("duration", 2*time.Hour, "planned time (1m to 24h)")
	asJSON := fs.Bool("json", false, "emit JSON")
	if err := fs.Parse(args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *d < time.Minute || *d > 24*time.Hour {
		fmt.Fprintln(os.Stderr, "duration must be 1m to 24h")
		return 2
	}
	r, err := obtainReport(false, time.Minute)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	plans, err := recommendations(r.Filter(fs.Args()), *d)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if *asJSON {
		if json.NewEncoder(os.Stdout).Encode(plans) != nil {
			return 1
		}
		return 0
	}
	fmt.Printf("Estimated headroom for %s at recent rates\n", *d)
	for _, result := range []string{"fits", "short", "unknown"} {
		for _, p := range plans {
			if p.Result != result {
				continue
			}
			fmt.Printf("%-8s %s [%s]\n", result, p.Name, p.ID)
			for _, e := range p.Limits {
				if e.RunsOut != nil {
					fmt.Printf("  %s may run out at %s\n", e.Window, e.RunsOut.Local().Format(time.RFC3339))
				}
			}
		}
	}
	return 0
}

type object = map[string]any

// A read-only, newline-delimited MCP stdio server. Session logs, settings
// and raw provider diagnostics are deliberately absent from both tools.
func serveMCP(in io.Reader, out io.Writer, read func() (status.Report, error)) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 4096), 1<<20)
	enc := json.NewEncoder(out)
	initialized, ready := false, false
	for sc.Scan() {
		var q struct {
			JSONRPC string
			ID      json.RawMessage
			Method  string
			Params  json.RawMessage
		}
		err := json.Unmarshal(sc.Bytes(), &q)
		res := object{"jsonrpc": "2.0", "id": q.ID}
		fail := func(code int, msg string) { res["error"] = object{"code": code, "message": msg} }
		switch {
		case err != nil:
			fail(-32700, "Parse error")
		case q.JSONRPC != "2.0" || q.Method == "":
			fail(-32600, "Invalid request")
		case q.ID == nil:
			if q.Method == "notifications/initialized" && initialized {
				ready = true
			}
			continue
		case q.Method == "initialize":
			initialized = true
			res["result"] = object{"protocolVersion": "2025-06-18", "capabilities": object{"tools": object{}}, "serverInfo": object{"name": "usagebat", "version": version.String()}}
		case q.Method == "ping":
			res["result"] = object{}
		case !ready:
			fail(-32002, "Not initialized")
		case q.Method == "tools/list":
			schema := func(props object) object {
				return object{"type": "object", "properties": props, "additionalProperties": false}
			}
			res["result"] = object{"tools": []object{
				{"name": "usagebat_status", "description": "Read cached quota and reset times for local accounts", "inputSchema": schema(object{})},
				{"name": "usagebat_recommend", "description": "Estimate which accounts can cover a job at recent rates. Unknown means insufficient evidence.", "inputSchema": schema(object{"minutes": object{"type": "integer", "minimum": 1, "maximum": 1440, "default": 120}})},
			}}
		case q.Method == "tools/call":
			var p struct {
				Name      string
				Arguments map[string]json.RawMessage
			}
			if json.Unmarshal(q.Params, &p) != nil || (p.Name != "usagebat_status" && p.Name != "usagebat_recommend") {
				fail(-32602, "Unknown tool")
				break
			}
			minutes := 120
			if len(p.Arguments) > 0 && (p.Name != "usagebat_recommend" || len(p.Arguments) != 1 || string(p.Arguments["minutes"]) == "null" || json.Unmarshal(p.Arguments["minutes"], &minutes) != nil || minutes < 1 || minutes > 1440) {
				fail(-32602, "Invalid arguments")
				break
			}
			r, err := read()
			for i := range r.Accounts {
				a := &r.Accounts[i]
				a.Note = ""
				a.Name = a.ID
				if a.Error != "" {
					a.Error = "unavailable"
				}
			}
			var output any = r
			if err == nil && p.Name == "usagebat_recommend" {
				output, err = recommendations(r, time.Duration(minutes)*time.Minute)
			}
			data, _ := json.Marshal(output)
			body := string(data)
			if err != nil {
				body = "No current data. Check the running usagebat app."
			}
			res["result"] = object{"content": []object{{"type": "text", "text": body}}, "isError": err != nil}
		default:
			fail(-32601, "Method not found")
		}
		if err := enc.Encode(res); err != nil {
			return err
		}
	}
	return sc.Err()
}
