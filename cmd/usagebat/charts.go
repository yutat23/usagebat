package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/history"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/render"
	"github.com/yutat23/usagebat/internal/webui"
)

// Chart geometry, in viewBox units. The page scales these to the column, so
// they set the proportion; two charts sit side by side at this shape.
const (
	chartW = 340
	chartH = 120
)

// rangeChoices are the chart ranges offered, in days. Only those the history
// keeps are offered.
var rangeChoices = []int{1, 3, 7, 14, 30, 90}

// overviewSections is the Overview panel: a tile per account saying where
// it stands now, then the charts of how it got there.
func (a *app) overviewSections(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, f fields) []webui.Section {
	now := time.Now()
	sections := []webui.Section{a.statusSection(cfg, snap, now, p)}
	return append(sections, a.chartSections(cfg, snap, now, p)...)
}

// statusSection is a tile per account, in the user's service order, with
// the refresh beside its title.
func (a *app) statusSection(cfg *config.Config, snap *model.Snapshot, now time.Time, p i18n.Printer) webui.Section {
	section := webui.Section{Title: p.T("statusNow"), Grid: true}
	if at := refreshedAt(snap, p); at != "" {
		section.Tools = append(section.Tools, webui.Row{Kind: webui.KindText, Label: at})
	}
	section.Tools = append(section.Tools, webui.Row{
		ID: idRefresh, Label: p.T("refreshNow"), Kind: webui.KindAction,
		Button: p.T("refreshButton"), Done: p.T("refreshed"), Heavy: true,
	})
	rank := map[string]int{}
	for i, family := range cfg.Services() {
		rank[family] = i
	}
	sources := append([]model.SourceStatus(nil), snap.Sources...)
	sort.SliceStable(sources, func(i, j int) bool {
		return rank[sourceFamily(sources[i].ID)] < rank[sourceFamily(sources[j].ID)]
	})
	palette := cfg.Palette()
	for _, src := range sources {
		section.Rows = append(section.Rows, statusTile(src, palette, now, p))
	}
	if len(section.Rows) == 0 {
		section.Rows = []webui.Row{{Kind: webui.KindText, Label: p.T("nothingCollected")}}
	}
	return section
}

// statusTile is one account: its tightest limit as the headline, a meter per
// period, and anything that went wrong.
func statusTile(src model.SourceStatus, palette config.Colors, now time.Time, p i18n.Printer) webui.Row {
	family := sourceFamily(src.ID)
	row := webui.Row{Label: src.Name, Kind: webui.KindTile,
		AccentLight: serviceColor(palette.Light, family), AccentDark: serviceColor(palette.Dark, family)}
	if row.Label == "" || row.Label == serviceName(family) {
		row.Label = serviceName(family)
	} else {
		row.Value = serviceName(family)
	}
	if src.Switcher != "" {
		row.Lines = append(row.Lines, p.T("switcher."+src.Switcher))
	}
	if src.Pending {
		row.Disabled, row.Lines = true, []string{p.T("fetching")}
		return row
	}
	if src.Err != "" {
		row.Warn = true
		row.Lines = append(row.Lines, src.Err)
		if needsSignIn(src.Err) {
			row.Lines = append(row.Lines, p.T("serviceNotFound."+family))
		}
	}
	lowest := -1.0
	for _, w := range model.AllWindows {
		st, ok := src.Windows[w]
		if !ok {
			continue
		}
		meter := webui.Meter{Label: p.WindowTitle(w), Text: "?", Level: "unknown", Note: p.FormatWindowReset(w, st.ResetsAt, now)}
		if st.Known {
			left := st.RemainingPercent()
			meter.Percent, meter.Known = left, true
			meter.Text = strconv.Itoa(int(left+0.5)) + "%"
			switch {
			case left < palette.CriticalBelow:
				meter.Level, meter.LevelText = "critical", p.T("colorCritical")
			case left < palette.WarnBelow:
				meter.Level, meter.LevelText = "warn", p.T("colorWarn")
			default:
				meter.Level = "good"
			}
			if lowest < 0 || left < lowest {
				lowest = left
			}
		} else {
			meter.LevelText = p.T("colorUnknown")
		}
		row.Meters = append(row.Meters, meter)
	}
	if lowest >= 0 {
		row.Big = strconv.Itoa(int(lowest+0.5)) + "%"
	}
	if src.RateLimitResets != nil {
		expires := earliestResetExpiry(src.RateLimitResets.Credits, now)
		row.Lines = append(row.Lines, p.BankedResets(src.RateLimitResets.AvailableCount, expires, now))
	}
	if src.Note != "" {
		row.Lines = append(row.Lines, p.TranslateNote(src.Note))
	}
	if len(row.Meters) == 0 && len(row.Lines) == 0 {
		row.Lines = []string{p.T("chartNoData")}
	}
	if !src.UpdatedAt.IsZero() {
		row.Detail = fmt.Sprintf(p.T("readingFrom"), src.UpdatedAt.Local().Format("15:04"))
	}
	return row
}

// serviceColor is a service's colour in one theme.
func serviceColor(t config.ThemeColors, family string) string {
	switch family {
	case model.SourceClaudeCode:
		return t.Claude
	case model.SourceCodex:
		return t.Codex
	case model.SourceCursor:
		return t.Cursor
	case model.SourceAntigravity:
		return t.Antigravity
	}
	return t.Unknown
}

// statusLine is one period in words: "5h · 62% left · resets in 2h".
func statusLine(w model.Window, st model.WindowStatus, now time.Time, p i18n.Printer) string {
	left := "?"
	if st.Known {
		left = strconv.Itoa(int(st.RemainingPercent()+0.5)) + "%"
	}
	parts := []string{p.WindowTitle(w), fmt.Sprintf(p.T("percentLeft"), left)}
	if r := p.FormatWindowReset(w, st.ResetsAt, now); r != "" {
		parts = append(parts, r)
	}
	return strings.Join(parts, " · ")
}

// needsSignIn guesses whether an error is one the user fixes by signing in,
// which is the only remedy the page can name for them.
func needsSignIn(err string) bool {
	lower := strings.ToLower(err)
	for _, hint := range []string{"login", "log in", "logged in", "sign in", "signed in", "auth", "401", "403", "credential", "api key", "not found"} {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// chartTools choose the range and the periods the charts cover. They sit
// beside the first chart's title and redraw the charts, so each is a full
// reload.
func chartTools(cfg *config.Config, p i18n.Printer) []webui.Row {
	days, windows := cfg.OverviewSettings()
	retention := cfg.HistorySettings().RetentionDays
	var choices []int
	for _, d := range rangeChoices {
		if d <= retention || d == days {
			choices = append(choices, d)
		}
	}
	if !slices.Contains(choices, days) {
		choices = append(choices, days)
		sort.Ints(choices)
	}
	ranges := webui.Row{Kind: webui.KindSegment, Label: p.T("chartRange"), Heavy: true}
	for _, d := range choices {
		ranges.Options = append(ranges.Options, webui.Option{
			Value: settingChoice("overview.rangeDays", strconv.Itoa(d)), Label: p.Days(d), Checked: d == days,
		})
	}

	shown := map[model.Window]bool{}
	for _, w := range windows {
		shown[w] = true
	}
	periods := webui.Row{Kind: webui.KindChips, Label: p.T("chartPeriods"), Heavy: true}
	for _, w := range model.AllWindows {
		periods.Options = append(periods.Options, webui.Option{
			Value: idOverviewWindowPfx + string(w), Label: p.WindowTitle(w),
			Checked: shown[w], Disabled: shown[w] && len(windows) == 1,
		})
	}
	return []webui.Row{periods, ranges}
}

// The three kinds of chart, which are also the overview's chart sections.
const (
	chartHeadroom = "remaining"
	chartTokens   = "tokens"
	chartActivity = "activity"
)

// chartSpec is one chart the overview can draw, at any size: the grid draws
// it small, and clicking it draws it again large.
type chartSpec struct {
	id, label, summary string
	draw               func(render.ChartOptions) render.Chart
}

// chartSpecs reads the history and lists every chart it supports, by kind.
// When there are none, why is the message key saying so.
//
// Reading the file happens per page load rather than on a timer: the settings
// screen is opened occasionally, and holding a week of samples in memory for a
// process that runs for weeks would cost more than the read.
func (a *app) chartSpecs(cfg *config.Config, snap *model.Snapshot, now time.Time, p i18n.Printer) (map[string][]chartSpec, string) {
	days, windows := cfg.OverviewSettings()
	recording := cfg.HistorySettings()
	rec := a.historyRecorder()
	if rec == nil || !recording.Enabled {
		return nil, "chartsHistoryOff"
	}
	samples, err := rec.Load(now.Add(-time.Duration(days)*24*time.Hour), now)
	if err != nil {
		log.Printf("history: %v", err)
	}
	if len(samples) < 2 {
		return nil, "chartsPending"
	}
	all := chartSeries(cfg, snap, samples, windows)
	if len(all) == 0 {
		return nil, "chartsNoSeries"
	}

	// One colour scale for every heatmap, so a dark cell means the same
	// amount whichever service it belongs to.
	heats := make([]history.Heatmap, len(all))
	peak := 0.0
	for i, series := range all {
		heats[i] = history.Activity(samples, series, time.Local)
		if m := heats[i].Max(); m > peak {
			peak = m
		}
	}
	// A missed sample or two is noise; a gap of an hour or more is the
	// machine asleep or the app closed.
	gap := 4 * time.Duration(recording.IntervalMinutes) * time.Minute
	if gap < time.Hour {
		gap = time.Hour
	}

	specs := map[string][]chartSpec{}
	add := func(kind string, series history.Series, label, summary string, draw func(render.ChartOptions) render.Chart) {
		specs[kind] = append(specs[kind], chartSpec{
			id: kind + ":" + string(series.Window) + ":" + series.Source, label: label, summary: summary, draw: draw,
		})
	}
	for i, series := range all {
		label := seriesLabel(series, snap, p)
		family := sourceFamily(series.Source)
		if points := history.Remaining(samples, series); len(points) > 1 {
			add(chartHeadroom, series, label, remainingSummary(points, p), func(o render.ChartOptions) render.Chart {
				o.FormatHover = p.ChartRemainingHover
				o.Gap = gap
				return render.RemainingChart(points, o)
			})
		}
		// A provider that reports no tokens would otherwise get an empty frame
		// saying so, which takes as much room as a real chart and says less.
		if points := history.TokenUsage(samples, series); consumed(points) {
			add(chartTokens, series, label, tokensSummary(points, p), func(o render.ChartOptions) render.Chart {
				o.FormatHover = func(at time.Time, v float64) string {
					return p.ChartTokensHover(at, render.FormatCount(v))
				}
				o.Service = family
				return render.UsageChart(points, o)
			})
		}
		if heat := heats[i]; heat.Max() > 0 {
			observed := history.Observed(samples, series, time.Local)
			add(chartActivity, series, label, heatSummary(heat, p), func(o render.ChartOptions) render.Chart {
				o.Width, o.Height = 0, 0 // the heatmap sizes itself
				o.Service = family
				o.HeatPeak = peak
				o.Observed = &observed
				days := p.Weekdays()
				o.FormatHeat = func(day, hour int, v float64) string {
					percent := ""
					if v > 0 {
						percent = render.FormatHeatPercent(v)
					}
					return p.ChartHeatHover(days[day], hour, percent, observed[day][hour] > 0)
				}
				return render.ActivityChart(heat, o)
			})
		}
	}
	return specs, ""
}

// chartSections lays the charts out in the overview: headroom, then tokens,
// then activity, each a grid of small charts.
func (a *app) chartSections(cfg *config.Config, snap *model.Snapshot, now time.Time, p i18n.Printer) []webui.Section {
	pending := func(key string) []webui.Section {
		return []webui.Section{{
			Title: p.T("chartRemaining"), Grid: true, Tools: chartTools(cfg, p),
			Rows: []webui.Row{{Label: p.T(key), Kind: webui.KindText}},
		}}
	}
	specs, why := a.chartSpecs(cfg, snap, now, p)
	if why != "" {
		return pending(why)
	}

	// The page follows the browser's theme, so the charts have to as well. A
	// page served to a dark browser with light charts looks broken, and the
	// server cannot know which it is — so both are drawn and CSS picks.
	var sections []webui.Section
	for _, kind := range []struct{ id, note string }{
		{chartHeadroom, ""}, {chartTokens, p.T("chartTokensHelp")}, {chartActivity, p.T("chartActivityHelp")},
	} {
		section := webui.Section{Title: chartTitle(kind.id, p), Note: kind.note, Grid: true}
		for _, spec := range specs[kind.id] {
			row := chartRow(spec, chartW, chartH, cfg, p)
			row.Zoom, row.ZoomLabel = spec.id, fmt.Sprintf(p.T("chartEnlarge"), spec.label)
			section.Rows = append(section.Rows, row)
		}
		if len(section.Rows) > 0 {
			sections = append(sections, section)
		}
	}
	if len(sections) == 0 {
		return pending("chartsPending")
	}
	sections[0].Tools = chartTools(cfg, p)
	return sections
}

// chartTitle names a kind of chart.
func chartTitle(kind string, p i18n.Printer) string {
	switch kind {
	case chartTokens:
		return p.T("chartTokens")
	case chartActivity:
		return p.T("chartActivity") + " — " + p.T("chartActivityUnit")
	}
	return p.T("chartRemaining")
}

// Enlarged charts are drawn on a bigger canvas rather than scaled up, so the
// lines gain detail while the labels keep their size. The heatmap has a fixed
// grid and is only scaled.
const (
	zoomW = 880
	zoomH = 320
)

// zoomChart draws one chart of the overview large, for the dialog that opens
// when it is clicked.
func (a *app) zoomChart(id string) (webui.Row, bool) {
	cfg := a.currentConfig()
	snap := a.snap.Load()
	if snap == nil {
		snap = &model.Snapshot{}
	}
	p := i18n.New(cfg.LanguageSetting())
	specs, _ := a.chartSpecs(cfg, snap, time.Now(), p)
	kind, _, _ := strings.Cut(id, ":")
	for _, spec := range specs[kind] {
		if spec.id == id {
			row := chartRow(spec, zoomW, zoomH, cfg, p)
			// Alone in its dialog, the chart says what kind it is: the
			// section title that named it is not there.
			row.Label = chartTitle(kind, p) + " · " + spec.label
			row.Group = kind
			return row, true
		}
	}
	return webui.Row{}, false
}

// consumed reports whether a series has anything worth plotting.
func consumed(points []history.Point) bool {
	if len(points) < 2 {
		return false
	}
	for _, p := range points {
		if p.Value > 0 {
			return true
		}
	}
	return false
}

// remainingSummary says in words what the line shows, for anyone who cannot
// see it: where it is now and how low it went.
func remainingSummary(points []history.Point, p i18n.Printer) string {
	low := points[0]
	for _, pt := range points {
		if pt.Value < low.Value {
			low = pt
		}
	}
	last := points[len(points)-1]
	return fmt.Sprintf(p.T("summaryRemaining"), last.Value, low.Value, p.ChartWhen(low.At))
}

func tokensSummary(points []history.Point, p i18n.Printer) string {
	total, peak := 0.0, points[0]
	for _, pt := range points {
		total += pt.Value
		if pt.Value > peak.Value {
			peak = pt
		}
	}
	return fmt.Sprintf(p.T("summaryTokens"), render.FormatCount(total),
		render.FormatCount(peak.Value), p.ChartWhen(peak.At))
}

func heatSummary(heat history.Heatmap, p i18n.Printer) string {
	day, hour := 0, 0
	for d := range heat {
		for h := range heat[d] {
			if heat[d][h] > heat[day][hour] {
				day, hour = d, h
			}
		}
	}
	return fmt.Sprintf(p.T("summaryHeat"), p.Weekdays()[day], hour)
}

// chartRow renders one chart for both themes. Only one is ever visible: the
// page's media query hides the other, which is how a server that cannot see
// the browser's theme still matches it.
func chartRow(spec chartSpec, width, height float64, cfg *config.Config, p i18n.Printer) webui.Row {
	var markup strings.Builder
	var hover render.Hover
	for _, dark := range []bool{false, true} {
		class := "only-light"
		if dark {
			class = "only-dark"
		}
		chart := spec.draw(render.ChartOptions{
			Palette:  render.PaletteFrom(cfg.Palette(), dark),
			Dark:     dark,
			Width:    width,
			Height:   height,
			Label:    spec.label + ". " + spec.summary,
			Weekdays: p.Weekdays(),
			Empty:    p.T("chartNoData"),
		})
		if len(hover.Pts) == 0 {
			hover = chart.Hover
		}
		markup.WriteString(`<span class="` + class + `">` + chart.SVG + `</span>`)
	}
	payload := ""
	if len(hover.Pts) > 0 {
		if raw, err := json.Marshal(hover); err == nil {
			payload = string(raw)
		}
	}
	return webui.Row{
		Label:  spec.label,
		Kind:   webui.KindChart,
		Detail: spec.summary,
		// The markup is built here from rendered charts; nothing in it comes
		// from anywhere a user could reach.
		SVG:   template.HTML(markup.String()),
		Hover: payload,
	}
}

// chartSeries picks what to plot: every recorded series of a service still
// being read, for the periods chosen for the charts, in the user's service
// order, then account order, then period order. The icon's selection does
// not narrow it: the icon is what to watch, the charts what to look back at.
func chartSeries(cfg *config.Config, snap *model.Snapshot, samples []history.Sample, windows []model.Window) []history.Series {
	wanted := map[model.Window]bool{}
	for _, w := range windows {
		wanted[w] = true
	}
	serviceRank := map[string]int{}
	for i, family := range cfg.Services() {
		serviceRank[family] = i
	}
	accountRank := map[string]int{}
	for i, src := range snap.Sources {
		accountRank[src.ID] = i
	}
	windowRank := map[model.Window]int{}
	for i, w := range model.AllWindows {
		windowRank[w] = i
	}
	rank := func(id string) int {
		if r, ok := accountRank[id]; ok {
			return r
		}
		return len(accountRank)
	}

	var out []history.Series
	for _, series := range history.Available(samples) {
		family := sourceFamily(series.Source)
		if !wanted[series.Window] || !cfg.Collecting(family) {
			continue
		}
		out = append(out, series)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if fa, fb := serviceRank[sourceFamily(a.Source)], serviceRank[sourceFamily(b.Source)]; fa != fb {
			return fa < fb
		}
		if ra, rb := rank(a.Source), rank(b.Source); ra != rb {
			return ra < rb
		}
		if a.Source != b.Source {
			return a.Source < b.Source
		}
		return windowRank[a.Window] < windowRank[b.Window]
	})
	return out
}

// seriesLabel prefers the name the provider reports, which is what the menu
// shows; the raw source id carries a directory hash nobody can read.
func seriesLabel(series history.Series, snap *model.Snapshot, p i18n.Printer) string {
	name := series.Source
	for _, src := range snap.Sources {
		if src.ID == series.Source && src.Name != "" {
			name = src.Name
			break
		}
	}
	return serviceName(name) + " · " + p.WindowTitle(series.Window)
}
