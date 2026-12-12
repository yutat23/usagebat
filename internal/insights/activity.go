package insights

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Activity is evidence from local CLI logs, never an allocation of quota.
// Only these metadata fields leave the scanner.
type Activity struct {
	At      int64  `json:"at"`
	Account string `json:"account"`
	Project string `json:"project"`
	Session string `json:"session"`
	Agent   string `json:"agent"`
	Model   string `json:"model"`
	Speed   string `json:"speed"`
	Tokens  int64  `json:"tokens"`
}

type ActivityReport struct {
	Rows    []Activity `json:"rows"`
	Partial bool       `json:"partial"`
}
type logFile struct {
	path, id string
	modified time.Time
	size     int64
}

// ActivitySince runs on explicit request only. Limit work even for very
// large archives, and flag incomplete coverage instead of extrapolating.
func ActivitySince(ctx context.Context, roots map[string]string, from time.Time) ActivityReport {
	var files []logFile
	out := ActivityReport{Rows: []Activity{}}
	for id, root := range roots {
		if root == "" {
			continue
		}
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				return err
			}
			if d.Type().IsRegular() && strings.HasSuffix(path, ".jsonl") {
				if info, err := d.Info(); err == nil && info.ModTime().After(from) {
					files = append(files, logFile{path, id, info.ModTime(), info.Size()})
				}
			}
			return nil
		})
		if err != nil && !os.IsNotExist(err) {
			out.Partial = true
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].modified.After(files[j].modified) })
	seen := map[string]bool{}
	budget := int64(192 << 20)
	for _, f := range files {
		if ctx.Err() != nil || budget <= 0 || len(out.Rows) >= 30000 {
			out.Partial = true
			break
		}
		if f.size > budget {
			out.Partial = true
			continue
		}
		budget -= f.size
		if !scanActivity(ctx, f, from, seen, &out) {
			out.Partial = true
		}
	}
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].At > out.Rows[j].At })
	return out
}

type logUsage struct {
	Input   int64  `json:"input_tokens"`
	Output  int64  `json:"output_tokens"`
	Created int64  `json:"cache_creation_input_tokens"`
	Read    int64  `json:"cache_read_input_tokens"`
	Speed   string `json:"speed"`
	Tier    string `json:"service_tier"`
}
type logLine struct {
	Type, Timestamp, Cwd, SessionID, AgentID, RequestID string
	IsSidechain                                         bool
	Message                                             struct {
		ID, Model string
		Usage     logUsage
	}
	Payload struct {
		ID, Type, Cwd, Model string
		Source               json.RawMessage
		Tier                 string `json:"service_tier"`
		Info                 struct {
			Total struct {
				Tokens int64 `json:"total_tokens"`
			} `json:"total_token_usage"`
		}
	}
}

func base(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if name == "" {
		return ""
	}
	return filepath.Base(name)
}

func scanActivity(ctx context.Context, f logFile, from time.Time, seen map[string]bool, out *ActivityReport) bool {
	file, err := os.Open(f.path)
	if err != nil {
		return false
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), 8<<20)
	a := Activity{Account: f.id, Session: strings.TrimSuffix(filepath.Base(f.path), ".jsonl")}
	var last int64
	for scanner.Scan() {
		if ctx.Err() != nil || len(out.Rows) >= 30000 {
			return false
		}
		b := scanner.Bytes()
		if !bytes.Contains(b, []byte("session_meta")) && !bytes.Contains(b, []byte("turn_context")) && !bytes.Contains(b, []byte("token_count")) && !bytes.Contains(b, []byte("input_tokens")) {
			continue
		}
		var line logLine
		if json.Unmarshal(b, &line) != nil {
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, line.Timestamp)
		if err != nil {
			continue
		}
		a.At = ts.Unix()
		p := line.Payload
		var key string
		switch line.Type {
		case "session_meta":
			a.Project = base(p.Cwd)
			if p.ID != "" {
				a.Session = p.ID
			}
			var source map[string]json.RawMessage
			if json.Unmarshal(p.Source, &source) == nil && source["subagent"] != nil {
				a.Agent = a.Session
			}
			continue
		case "turn_context":
			if p.Cwd != "" {
				a.Project = base(p.Cwd)
			}
			a.Model = p.Model
			a.Speed = p.Tier
			continue
		case "event_msg":
			if p.Type != "token_count" || p.Info.Total.Tokens <= last {
				continue
			}
			a.Tokens = p.Info.Total.Tokens - last
			last = p.Info.Total.Tokens
			key = f.id + "/" + a.Session + "/" + strconv.FormatInt(last, 10)
		case "assistant":
			u := line.Message.Usage
			a.Tokens = u.Input + u.Output + u.Read + u.Created
			a.Project = base(line.Cwd)
			if line.SessionID != "" {
				a.Session = line.SessionID
			}
			a.Model = line.Message.Model
			a.Speed = u.Speed
			if a.Speed == "" {
				a.Speed = u.Tier
			}
			a.Agent = line.AgentID
			if a.Agent == "" && (line.IsSidechain || strings.Contains(filepath.ToSlash(f.path), "/subagents/")) {
				a.Agent = strings.TrimSuffix(filepath.Base(f.path), ".jsonl")
			}
			if line.Message.ID != "" {
				key = f.id + "/" + line.Message.ID + "/" + line.RequestID
			}
		default:
			continue
		}
		if ts.Before(from) || a.Tokens <= 0 || key != "" && seen[key] {
			continue
		}
		if key != "" {
			seen[key] = true
		}
		out.Rows = append(out.Rows, a)
	}
	return scanner.Err() == nil
}
