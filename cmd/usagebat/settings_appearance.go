package main

import (
	"encoding/base64"
	"fmt"
	"html/template"
	"log"
	"math"
	"strconv"
	"strings"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/i18n"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/render"
	"github.com/yutat23/usagebat/internal/webui"
)

// idResetColorsPfx restores one theme's colours: "colors:reset:dark".
const idResetColorsPfx = "colors:reset:"

// appearanceSections is the Appearance tab: a preview of the icon in both
// themes, each theme's colours, and the thresholds that pick between them.
func (a *app) appearanceSections(cfg *config.Config, p i18n.Printer, f fields) []webui.Section {
	editable := cfg.EditableSettings()
	preview := webui.Section{Title: p.T("iconPreview")}
	for _, theme := range []struct {
		key  string
		dark bool
	}{{"light", false}, {"dark", true}} {
		if img := previewIcon(cfg, theme.dark); img != "" {
			preview.Rows = append(preview.Rows, webui.Row{
				Kind: webui.KindPreview, Image: img, Group: theme.key,
				Label: p.T(theme.key + "Colors"),
			})
		}
	}
	out := []webui.Section{preview}

	colorFields := []struct{ key, label string }{
		{"good", "colorGood"}, {"warn", "colorWarn"}, {"critical", "colorCritical"},
		{"unknown", "colorUnknown"}, {"claude", "colorClaude"}, {"codex", "colorCodex"},
		{"cursor", "colorCursor"}, {"antigravity", "colorAntigravity"},
		{"period", "colorPeriod"}, {"textOnFill", "colorTextOnFill"},
	}
	defaults := config.Default().Colors
	for _, theme := range []struct {
		key, title      string
		colors, shipped config.ThemeColors
	}{{"light", p.T("lightColors"), editable.Colors.Light, defaults.Light},
		{"dark", p.T("darkColors"), editable.Colors.Dark, defaults.Dark}} {
		values := themeValues(theme.colors)
		shipped := themeValues(theme.shipped)
		section := webui.Section{Title: theme.title}
		section.Rows = append(section.Rows, contrastRow(theme.colors, p))
		for _, field := range colorFields {
			section.Rows = append(section.Rows, webui.Row{
				ID: "setting:colors." + theme.key + "." + field.key, Label: p.T(field.label),
				Value: values[field.key], Kind: webui.KindColor, Placeholder: shipped[field.key],
				SubmitLabel: p.T("save"), Heavy: true,
			})
		}
		section.Rows = append(section.Rows, webui.Row{
			ID: idResetColorsPfx + theme.key, Label: p.T("resetColors"), Kind: webui.KindAction,
			Confirm: fmt.Sprintf(p.T("confirmResetColors"), theme.title), Done: p.T("reset"), Heavy: true,
			Disabled: theme.colors == theme.shipped,
		})
		out = append(out, section)
	}

	warn := f.input("colors.warnBelow", p.T("warnBelow"),
		strconv.FormatFloat(editable.Colors.WarnBelow, 'f', -1, 64), "number", "1", "100", p.T("warnBelowDetail"))
	critical := f.input("colors.criticalBelow", p.T("criticalBelow"),
		strconv.FormatFloat(editable.Colors.CriticalBelow, 'f', -1, 64), "number", "1", "100", p.T("criticalBelowDetail"))
	warn.Heavy, critical.Heavy = true, true
	return append(out, webui.Section{Title: p.T("colorThresholds"), Rows: []webui.Row{warn, critical}})
}

func themeValues(t config.ThemeColors) map[string]string {
	return map[string]string{
		"good": t.Good, "warn": t.Warn, "critical": t.Critical, "unknown": t.Unknown,
		"claude": t.Claude, "codex": t.Codex, "cursor": t.Cursor, "antigravity": t.Antigravity,
		"period": t.Period, "textOnFill": t.TextOnFill,
	}
}

// previewIcon draws the icon as it would look with these colours, with one
// gauge in each state so every fill colour shows.
func previewIcon(cfg *config.Config, dark bool) template.URL {
	colors := cfg.Palette()
	sample := func(service string, w model.Window, used float64) render.Cell {
		return render.Cell{Service: service, Period: w.Label(),
			Status: model.WindowStatus{Window: w, Known: true, UsedPercent: used}}
	}
	cells := []render.Cell{
		sample(model.SourceClaudeCode, model.Window5h, 100-math.Min(99, colors.WarnBelow+30)),
		sample(model.SourceCodex, model.WindowWeekly, 100-(colors.WarnBelow+colors.CriticalBelow)/2),
		sample(model.SourceCursor, model.WindowMonthly, 100-math.Max(1, colors.CriticalBelow/2)),
		{Service: model.SourceAntigravity, Period: model.Window5h.Label(),
			Status: model.WindowStatus{Window: model.Window5h}},
	}
	icon := render.StripCells(cells, render.Options{
		Mode: cfg.Mode(), Palette: render.PaletteFrom(colors, dark), Scale: 3,
	})
	data, err := render.PNG(icon.Image)
	if err != nil {
		log.Printf("preview: %v", err)
		return ""
	}
	return template.URL("data:image/png;base64," + base64.StdEncoding.EncodeToString(data))
}

// contrastRow checks the percentage text against each fill it is drawn on.
// Below 3:1 a figure in the icon is hard to read.
func contrastRow(t config.ThemeColors, p i18n.Printer) webui.Row {
	var parts []string
	low := false
	for _, fill := range []struct{ label, hex string }{
		{p.T("colorGood"), t.Good}, {p.T("colorWarn"), t.Warn}, {p.T("colorCritical"), t.Critical},
	} {
		ratio := contrast(t.TextOnFill, fill.hex)
		low = low || ratio < 3
		parts = append(parts, fmt.Sprintf("%s %.1f:1", fill.label, ratio))
	}
	row := webui.Row{Kind: webui.KindStatus, Label: p.T("textContrast"), Detail: strings.Join(parts, " · ")}
	if low {
		row.Warn = true
		row.Detail += " — " + p.T("textContrastLow")
	}
	return row
}

// contrast is the WCAG contrast ratio of two #RRGGBB colours.
func contrast(a, b string) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func luminance(hex string) float64 {
	hex = strings.TrimPrefix(hex, "#")
	if len(hex) != 6 {
		return 0
	}
	channel := func(s string) float64 {
		v, err := strconv.ParseUint(s, 16, 8)
		if err != nil {
			return 0
		}
		c := float64(v) / 255
		if c <= 0.04045 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*channel(hex[0:2]) + 0.7152*channel(hex[2:4]) + 0.0722*channel(hex[4:6])
}
