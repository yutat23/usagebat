package claudecode

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
)

// fakeClaude installs a shell script standing in for the CLI. It records its
// arguments to args.txt next to itself and then runs body.
func fakeClaude(t *testing.T, dir, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in CLI is a shell script")
	}
	path := filepath.Join(dir, "claude")
	script := "#!/bin/sh\necho \"$@\" >> " + filepath.Join(dir, "args.txt") + "\n" + body + "\n"
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

// usageJSON is what the CLI prints for /usage, with result as its text.
func usageJSON(result string) string {
	return fmt.Sprintf(`printf '%%s' '{"is_error":false,"subtype":"success","result":%q}'`, result)
}

func runProvider(t *testing.T, dir, bin string) *Provider {
	t.Helper()
	c := config.Default().Sources.ClaudeCode
	c.ProjectsDir = dir
	c.UsageCacheFile = filepath.Join(dir, ".claude.json")
	c.UsageCommand.Path = bin
	p := New(&c)
	p.RequestAuthoritative()
	return p
}

func recordedArgs(t *testing.T, dir string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

// /usage needs none of the user's MCP servers, and starting them was most of
// what the run cost.
func TestUsageRunSkipsMCPServers(t *testing.T) {
	dir := t.TempDir()
	bin := fakeClaude(t, dir, usageJSON("Current session: 30% used · resets Aug 2 at 7:20pm"))

	st := runProvider(t, dir, bin).Collect(time.Now())

	if got := st.Windows[model.Window5h].UsedPercent; got != 30 {
		t.Fatalf("5h = %v%%, want 30%% from /usage (note %q)", got, st.Note)
	}
	runs := recordedArgs(t, dir)
	if len(runs) != 1 || !strings.Contains(runs[0], "--strict-mcp-config") {
		t.Errorf("runs = %q, want one run with --strict-mcp-config", runs)
	}
}

// A CLI too old for the flags is asked again without them, rather than the
// reading being lost.
func TestUsageRunRetriesWithoutFlagsAnOldCLIRejects(t *testing.T) {
	dir := t.TempDir()
	bin := fakeClaude(t, dir, `case "$*" in
*--strict-mcp-config*) echo "error: unknown option '--strict-mcp-config'" >&2; exit 1;;
esac
`+usageJSON("Current session: 30% used · resets Aug 2 at 7:20pm"))

	st := runProvider(t, dir, bin).Collect(time.Now())

	if got := st.Windows[model.Window5h].UsedPercent; got != 30 {
		t.Fatalf("5h = %v%%, want the retried reading (note %q)", got, st.Note)
	}
	if runs := recordedArgs(t, dir); len(runs) != 2 || strings.Contains(runs[1], "--strict-mcp-config") {
		t.Errorf("runs = %q, want a second run without the flags", runs)
	}
}

// Current releases rewrite the usage cache while answering /usage. That JSON
// is read alongside the prose, so a change in the wording does not lose the
// figures.
func TestUsageRunReadsTheCacheItRewrote(t *testing.T) {
	dir := t.TempDir()
	cache := filepath.Join(dir, ".claude.json")
	reset := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	bin := fakeClaude(t, dir, fmt.Sprintf(`now=$(($(date +%%s) * 1000))
printf '{"cachedUsageUtilization":{"fetchedAtMs":%%s,"utilization":{"five_hour":{"utilization":40,"resets_at":"%s"},"seven_day":{"utilization":10,"resets_at":"%s"}}}}' "$now" > %s
`, reset, reset, cache)+usageJSON("Your session is 40% through, in new wording\nCurrent week (Sonnet): 25% used · resets Aug 6 at 9am"))

	st := runProvider(t, dir, bin).Collect(time.Now())

	if got := st.Windows[model.Window5h].UsedPercent; got != 40 {
		t.Errorf("5h = %v%%, want 40%% from the rewritten cache (note %q)", got, st.Note)
	}
	// The text names a tighter weekly limit than the cache carries; it wins.
	if got := st.Windows[model.WindowWeekly].UsedPercent; got != 25 {
		t.Errorf("weekly = %v%%, want the tighter 25%% from the text", got)
	}
}

// A cache left from before the run is not this run's answer.
func TestUsageRunIgnoresACacheItDidNotWrite(t *testing.T) {
	dir := t.TempDir()
	writeUsageCache(t, filepath.Join(dir, ".claude.json"), 90, time.Now().Add(-10*time.Minute))
	bin := fakeClaude(t, dir, usageJSON("Current session: 30% used · resets Aug 2 at 7:20pm"))

	st := runProvider(t, dir, bin).Collect(time.Now())

	if got := st.Windows[model.Window5h].UsedPercent; got != 30 {
		t.Errorf("5h = %v%%, want /usage's 30%%, not the old cache's 90%%", got)
	}
}
