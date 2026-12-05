package main

import (
	"encoding/json"
	"fmt"
	"html/template"
	"log"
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

// overviewSections is the Overview tab: where every service stands now, what
// the charts show, and the charts.
func (a *app) overviewSections(cfg *config.Config, snap *model.Snapshot, p i18n.Printer, f fields) []webui.Section {
	now := time.Now()
	sections := []webui.Section{a.statusSection(cfg, snap, now, p)}
	sections = append(sections, chartControls(cfg, p, f))
	return append(sections, a.chartSections(cfg, snap, now, p)...)
}

// statusSection is one card per account: what is left, when it resets, and
// what went wrong if anything did.
func (a *app) statusSection(cfg *config.Config, snap *model.Snapshot, now time.Time, p i18n.Printer) webui.Section {
	section := webui.Section{Title: p.T("statusNow"), Grid: true}
	for _, src := range snap.Sources {
		section.Rows = append(section.Rows, statusCard(src, now, p))
	}
	section.Rows = append(section.Rows, webui.Row{
		ID: idRefresh, Label: p.T("refreshNow"), Kind: webui.KindAction,
		Detail: refreshedAt(snap, p), Done: p.T("refreshed"), Heavy: true,
	})
	return section
}

func statusCard(src model.SourceStatus, now time.Time, p i18n.Printer) webui.Row {
	row := webui.Row{Label: src.Name, Kind: webui.KindStatus}
	if row.Label == "" {
		row.Label = serviceName(sourceFamily(src.ID))
	}
	if src.Pending {
		row.Lines = []string{p.T("fetching")}
		return row
	}
	if src.Err != "" {
		row.Warn = true
		row.Lines = append(row.Lines, src.Err)
		if needsSignIn(src.Err) {
			row.Lines = append(row.Lines, p.T("serviceNotFound."+sourceFamily(src.ID)))
		}
	}
	for _, w := range model.AllWindows {
		if st, ok := src.Windows[w]; ok {
			row.Lines = append(row.Lines, statusLine(w, st, now, p))
		}
	}
	if src.RateLimitResets != nil {
		expires := earliestResetExpiry(src.RateLimitResets.Credits, now)
		row.Lines = append(row.Lines, p.BankedResets(src.RateLimitResets.AvailableCount, expires, now))
	}
	if src.Note != "" {
		row.Lines = append(row.Lines, p.TranslateNote(src.Note))
	}
	if len(row.Lines) == 0 {
		row.Lines = []string{p.T("chartNoData")}
	}
	if !src.UpdatedAt.IsZero() {
		row.Detail = fmt.Sprintf(p.T("readingFrom"), src.UpdatedAt.Local().Format("15:04"))
	}
	return row
}

// statusLine is one period of a status card: "5h · 62% left · resets in 2h".
func statusLine(w model.Window, st model.WindowStatus, now time.Time, p i18n.Printer) string {
	left := "?"
	if st.Known {
		left = strconv.Itoa(int(st.RemainingPercent()+0.5)) + "%"
	}
	parts := []string{p.WindowTitle(w), fmt.Sprintf(p.T("percentLeft"), left)}
	if r := p.FormatReset(st.ResetsAt, now); r != "" {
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

// chartControls choose the range and the periods the charts cover. They
// redraw the charts, so each is a full reload.
func chartControls(cfg *config.Config, p i18n.Printer, f fields) webui.Section {
	days, windows := cfg.OverviewSettings()
	retention := cfg.HistorySettings().RetentionDays
	var options []webui.Option
	seen := false
	for _, d := range rangeChoices {
		if d > retention && d != days {
			continue
		}
		seen = seen || d == days
		options = append(options, webui.Option{Value: strconv.Itoa(d), Label: p.Days(d)})
	}
	if !seen {
		options = append(options, webui.Option{Value: strconv.Itoa(days), Label: p.Days(days)})
		sort.Slice(options, func(i, j int) bool {
			a, _ := strconv.Atoi(options[i].Value)
			b, _ := strconv.Atoi(options[j].Value)
			return a < b
		})
	}
	rangeRow := f.selectRow("overview.rangeDays", p.T("chartRange"), strconv.Itoa(days), options)
	rangeRow.Heavy = true
	rangeRow.Detail = fmt.Sprintf(p.T("chartRangeDetail"), retention)
	section := webui.Section{Title: p.T("chartSettings"), Rows: []webui.Row{rangeRow}}

	shown := map[model.Window]bool{}
	for _, w := range windows {
		shown[w] = true
	}
	for _, w := range model.AllWindows {
		row := webui.Row{
			ID: idOverviewWindowPfx + string(w), Label: p.WindowTitle(w),
			Kind: webui.KindToggle, Checked: shown[w], Heavy: true,
		}
		if shown[w] && len(windows) == 1 {
			row.Disabled, row.Detail = true, p.T("problem.lastWindow")
		}
		section.Rows = append(section.Rows, row)
	}
	return section
}

// chartSections builds the usage charts from recorded history.
//
// Reading the file happens per page load rather than on a timer: the settings
// screen is opened occasionally, and holding a week of samples in memory for a
// process that runs for weeks would cost more than the read.
func (a *app) chartSections(cfg *config.Config, snap *model.Snapshot, now time.Time, p i18n.Printer) []webui.Section {
	days, windows := cfg.OverviewSettings()
	recording := cfg.HistorySettings()
	heading := p.T("chartRemaining") + " — " + fmt.Sprintf(p.T("lastNDays"), days)
	pending := func(key string) []webui.Section {
		return []webui.Section{{
			Title: heading,
			Rows:  []webui.Row{{Label: p.T(key), Kind: webui.KindText}},
		}}
	}
	if a.recorder == nil || !recording.Enabled {
		return pending("chartsHistoryOff")
	}
	samples, err := a.recorder.Load(now.Add(-time.Duration(days)*24*time.Hour), now)
	if err != nil {
		log.Printf("history: %v", err)
	}
	if len(samples) < 2 {
		return pending("chartsPending")
	}
	all := chartSeries(cfg, snap, samples, windows)
	if len(all) == 0 {
		return pending("chartsNoSeries")
	}

	// The page follows the browser's theme, so the charts have to as well. A
	// page served to a dark browser with light charts looks broken, and the
	// server cannot know which it is — so both are drawn and CSS picks.
	remaining := webui.Section{Title: heading}
	var tokens, activity webui.Section
	tokens.Title = p.T("chartTokens")
	activity.Title = p.T("chartActivity") + " — " + p.T("chartActivityUnit")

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

	for i, series := range all {
		label := seriesLabel(series, snap, p)
		family := sourceFamily(series.Source)
		if points := history.Remaining(samples, series); len(points) > 1 {
			remaining.Rows = append(remaining.Rows, chartRow(label, func(o render.ChartOptions) render.Chart {
				o.FormatHover = p.ChartRemainingHover
				o.Gap = gap
				return render.RemainingChart(points, o)
			}, cfg, p, label, remainingSummary(points, p)))
		}
		// A provider that reports no tokens would otherwise get an empty frame
		// saying so, which takes as much room as a real chart and says less.
		if points := history.TokenUsage(samples, series); consumed(points) {
			tokens.Rows = append(tokens.Rows, chartRow(label, func(o render.ChartOptions) render.Chart {
				o.FormatHover = func(at time.Time, v float64) string {
					return p.ChartTokensHover(at, render.FormatCount(v))
				}
				o.Service = family
				return render.UsageChart(points, o)
			}, cfg, p, label, tokensSummary(points, p)))
		}
		if heat := heats[i]; heat.Max() > 0 {
			observed := history.Observed(samples, series, time.Local)
			activity.Rows = append(activity.Rows, chartRow(label, func(o render.ChartOptions) render.Chart {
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
			}, cfg, p, label, heatSummary(heat, p)))
		}
	}
	activity.Note = p.T("chartActivityHelp")
	tokens.Note = p.T("chartTokensHelp")

	sections := []webui.Section{}
	for _, section := range []webui.Section{remaining, tokens, activity} {
		if len(section.Rows) > 0 {
			section.Grid = true
			sections = append(sections, section)
		}
	}
	if len(sections) == 0 {
		return pending("chartsPending")
	}
	return sections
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
func chartRow(caption string, draw func(render.ChartOptions) render.Chart,
	cfg *config.Config, p i18n.Printer, label, summary string) webui.Row {

	var markup strings.Builder
	var hover render.Hover
	for _, dark := range []bool{false, true} {
		class := "only-light"
		if dark {
			class = "only-dark"
		}
		chart := draw(render.ChartOptions{
			Palette:  render.PaletteFrom(cfg.Palette(), dark),
			Dark:     dark,
			Width:    chartW,
			Height:   chartH,
			Label:    label + ". " + summary,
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
		Label:  caption,
		Kind:   webui.KindChart,
		Detail: summary,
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
