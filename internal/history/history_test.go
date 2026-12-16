package history

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yutat23/usagebat/internal/model"
)

func snapshotAt(remaining float64, tokens int64) *model.Snapshot {
	src := model.SourceStatus{
		ID: model.SourceClaudeCode,
		Windows: map[model.Window]model.WindowStatus{
			model.Window5h: {Known: true, UsedPercent: 100 - remaining},
		},
		Tokens: map[model.Window]model.Tokens{
			model.Window5h: {Input: tokens},
		},
	}
	return &model.Snapshot{Sources: []model.SourceStatus{src}}
}

func TestObserveRecordsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	r := NewAt(path, Options{Interval: time.Minute})
	start := time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)

	for i, remaining := range []float64{100, 80, 55} {
		wrote, err := r.Observe(snapshotAt(remaining, int64(i)*1000), start.Add(time.Duration(i)*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		if !wrote {
			t.Fatalf("sample %d was not recorded", i)
		}
	}

	samples, err := r.Load(time.Time{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 3 {
		t.Fatalf("got %d samples, want 3", len(samples))
	}
	if got := samples[2].Entries[0].Remaining; got != 55 {
		t.Errorf("last remaining = %v, want 55", got)
	}
	if samples[0].At >= samples[1].At {
		t.Error("samples must come back oldest first")
	}
}

// The refresh loop runs every minute. Recording every one of those would make
// the file forty times bigger for detail no chart of a week can show.
func TestObserveHonoursTheInterval(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	r := NewAt(path, Options{Interval: 5 * time.Minute})
	start := time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)

	if wrote, _ := r.Observe(snapshotAt(90, 0), start); !wrote {
		t.Fatal("the first sample is always recorded")
	}
	if wrote, _ := r.Observe(snapshotAt(89, 0), start.Add(time.Minute)); wrote {
		t.Fatal("a sample one minute later must be skipped")
	}
	if wrote, _ := r.Observe(snapshotAt(80, 0), start.Add(6*time.Minute)); !wrote {
		t.Fatal("a sample past the interval must be recorded")
	}
}

func TestObserveSkipsSnapshotsWithNothingKnown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	r := NewAt(path, Options{})
	snap := &model.Snapshot{Sources: []model.SourceStatus{{
		ID:      model.SourceCodex,
		Windows: map[model.Window]model.WindowStatus{model.Window5h: {Known: false}},
	}}}

	wrote, err := r.Observe(snap, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if wrote {
		t.Fatal("a snapshot with no known values must not be recorded")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("nothing to record should not create the file")
	}
}

func TestPruneDropsSamplesPastRetention(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	r := NewAt(path, Options{Interval: time.Minute, Retention: 48 * time.Hour})
	now := time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)

	// Written directly: Observe would refuse timestamps this far apart only
	// after the first, and the point here is what pruning keeps.
	old := Sample{At: now.Add(-72 * time.Hour).Unix(), Entries: []Entry{{
		Source: model.SourceClaudeCode, Window: model.Window5h, Remaining: 50,
	}}}
	recent := Sample{At: now.Add(-time.Hour).Unix(), Entries: []Entry{{
		Source: model.SourceClaudeCode, Window: model.Window5h, Remaining: 60,
	}}}
	if err := r.rewrite([]Sample{old, recent}); err != nil {
		t.Fatal(err)
	}

	if _, err := r.Observe(snapshotAt(70, 0), now); err != nil {
		t.Fatal(err)
	}
	samples, err := r.Load(time.Time{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("got %d samples, want the recent one plus the new one", len(samples))
	}
	for _, sample := range samples {
		if sample.Time().Before(now.Add(-48 * time.Hour)) {
			t.Errorf("sample from %s survived pruning", sample.Time())
		}
	}
}

// A crash mid-write leaves a partial final line. Losing weeks of history to it
// would be worse than ignoring it.
func TestLoadSkipsACorruptLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	content := `{"t":1754208000,"e":[{"s":"claude-code","w":"5h","r":90}]}
{"t":1754208300,"e":[{"s":"claude-co
{"t":1754208600,"e":[{"s":"claude-code","w":"5h","r":70}]}
`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	samples, err := NewAt(path, Options{}).Load(time.Time{}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 {
		t.Fatalf("got %d samples, want the two intact ones", len(samples))
	}
}

func TestLoadFiltersByRange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	r := NewAt(path, Options{Interval: time.Minute})
	start := time.Date(2026, 8, 3, 9, 0, 0, 0, time.UTC)
	for i := 0; i < 5; i++ {
		if _, err := r.Observe(snapshotAt(float64(90-i), 0), start.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}

	samples, err := r.Load(start.Add(time.Minute), start.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(samples) != 3 {
		t.Fatalf("got %d samples, want the three inside the range", len(samples))
	}
}

// Recording is disabled when the config directory cannot be resolved. That
// must be quiet, not an error on every refresh.
func TestDisabledRecorderIsInert(t *testing.T) {
	r := NewAt("", Options{})
	wrote, err := r.Observe(snapshotAt(50, 0), time.Now())
	if wrote || err != nil {
		t.Fatalf("wrote %v, err %v; want a silent no-op", wrote, err)
	}
	samples, err := r.Load(time.Time{}, time.Time{})
	if len(samples) != 0 || err != nil {
		t.Fatalf("samples %v, err %v; want nothing", samples, err)
	}
}

func TestClearForgetsEverything(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	r := NewAt(path, Options{Interval: time.Minute})
	snap := &model.Snapshot{Sources: []model.SourceStatus{{
		ID: model.SourceCodex, Windows: map[model.Window]model.WindowStatus{model.Window5h: {Known: true}},
	}}}
	now := time.Now()
	if _, err := r.Observe(snap, now); err != nil {
		t.Fatal(err)
	}
	if r.Size() == 0 {
		t.Fatal("nothing was written")
	}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	if r.Size() != 0 {
		t.Fatal("the file survived")
	}
	// Recording carries on straight away rather than waiting out the interval.
	if wrote, err := r.Observe(snap, now.Add(time.Second)); err != nil || !wrote {
		t.Fatalf("observe after clear = %v, %v", wrote, err)
	}
}

func TestRecentCacheFollowsAppendAndClear(t *testing.T) {
	r := NewAt(filepath.Join(t.TempDir(), "history.jsonl"), Options{Interval: time.Minute})
	now := time.Now().Truncate(time.Second)
	if got, err := r.Recent(now.Add(-time.Hour), now); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
	snap := snapshotAt(45, 10)
	src := &snap.Sources[0]
	src.UpdatedAt = now.Add(-time.Minute)
	w := src.Windows[model.Window5h]
	w.ResetsAt = now.Add(time.Hour)
	src.Windows[model.Window5h] = w
	if _, err := r.Observe(snap, now); err != nil {
		t.Fatal(err)
	}
	got, err := r.Recent(now.Add(-time.Hour), now)
	if err != nil || len(got) != 1 || got[0].Entries[0].Observed != src.UpdatedAt.Unix() || got[0].Entries[0].Reset != w.ResetsAt.Unix() {
		t.Fatal(got, err)
	}
	if err := r.Clear(); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Recent(now.Add(-time.Hour), now); err != nil || len(got) != 0 {
		t.Fatal(got, err)
	}
}

func TestSwitcherFirstReadingAndLast(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.jsonl")
	r := NewAt(path, Options{Interval: 5 * time.Minute})
	start := time.Now().Truncate(time.Second)
	observe := func(m int, id string, left float64, want bool) {
		t.Helper()
		snap := snapshotAt(left, 0)
		snap.Sources[0].ID = id
		snap.Sources[0].Switcher = "active"
		snap.Sources = append(snap.Sources, snapshotAt(80, 0).Sources[0])
		if wrote, err := r.Observe(snap, start.Add(time.Duration(m)*time.Minute)); err != nil || wrote != want {
			t.Fatalf("minute %d: %v %v", m, wrote, err)
		}
	}
	observe(0, "a", 48, true)
	observe(1, "b", 92, true)
	observe(2, "b", 89, false)
	now := start.Add(6 * time.Minute)
	if s := r.Last("a", now); len(s.Entries) != 1 || s.Entries[0].Remaining != 48 {
		t.Fatal(s)
	}
	observe(5, "b", 81, true)
	for _, reader := range []*Recorder{r, NewAt(path, Options{})} {
		if s := reader.Last("b", now); len(s.Entries) != 1 || s.Entries[0].Remaining != 81 {
			t.Fatal(s)
		}
		samples, err := reader.Load(start, now)
		if err != nil || len(samples) != 3 || len(samples[1].Entries) != 1 {
			t.Fatal(samples, err)
		}
	}
	if err := r.Clear(); err != nil || len(r.Last("a", now).Entries) != 0 {
		t.Fatal("clear left a cached reading")
	}
}
