package insights

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestActivityUsesDeltasAndExplicitMetadata(t *testing.T) {
	dir := t.TempDir()
	ts := time.Now().UTC().Format(time.RFC3339)
	logs := `{"type":"session_meta","payload":{"id":"s","cwd":"/private/work/demo","source":{"subagent":{}}}}
{"type":"turn_context","payload":{"model":"m","service_tier":"fast"}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":100}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":100}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"total_tokens":120}}}}`
	logs = strings.ReplaceAll(logs, `{"type":`, `{"timestamp":"`+ts+`","type":`)
	if err := os.WriteFile(filepath.Join(dir, "a.jsonl"), []byte(logs), 0600); err != nil {
		t.Fatal(err)
	}
	claude := `{"type":"assistant","timestamp":"` + ts + `","message":{"id":"abc","usage":{"input_tokens":11,"output_tokens":12,"cache_read_input_tokens":5},"content":"secret"}}`
	if err := os.WriteFile(filepath.Join(dir, "b.jsonl"), []byte(claude+"\n"+claude), 0600); err != nil {
		t.Fatal(err)
	}
	report := ActivitySince(context.Background(), map[string]string{"user": dir}, time.Now().Add(-time.Hour))
	data, _ := json.Marshal(report)
	if report.Partial || len(report.Rows) != 3 || strings.Contains(string(data), "private") || strings.Contains(string(data), "secret") {
		t.Fatalf("bad report: %s", data)
	}
	var total int64
	for _, a := range report.Rows {
		total += a.Tokens
		if a.Session == "s" && (a.Model != "m" || a.Agent != "s" || a.Speed != "fast" || a.Project != "demo") {
			t.Fatalf("metadata %+v", a)
		}
	}
	if total != 148 {
		t.Fatalf("total=%d", total)
	}
}
