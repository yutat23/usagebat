// Package render draws the tray artwork on a dot grid and scales it up, so the
// result reads as pixel art at any size.
package render

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
)

// Battery sprite geometry, in dots.
//
//	 0            14 1516
//	0 ##############        <- body outline, 15 wide
//	1 #............#
//	3 #............#  ##    <- terminal, 2x5
//	9 #............#
//	10##############
const (
	bodyW    = 15
	batteryH = 11
	tipW     = 2
	tipH     = 5
	batteryW = bodyW + tipW // 17
	innerX   = 1
	innerY   = 1
	innerW   = bodyW - 2 // 13
	innerH   = batteryH - 2
	labelH   = glyphH
	labelGap = 2
	cellGap  = 3
)

// Palette is the resolved colour set.
type Palette struct {
	Good, Warn, Critical                       rgba
	Unknown                                    rgba
	Claude, Codex, Cursor, Antigravity, Period rgba
	TextOnFill                                 rgba
	WarnBelow                                  float64
	CriticalBelow                              float64
}

// PaletteFrom resolves configured hex strings, falling back to the defaults for
// anything unparseable.
func PaletteFrom(c config.Colors, dark bool) Palette {
	t := c.Light
	if dark {
		t = c.Dark
	}
	return Palette{
		Good:          parseHex(t.Good, rgba{0x15, 0x80, 0x3D, 0xFF}),
		Warn:          parseHex(t.Warn, rgba{0xA1, 0x62, 0x07, 0xFF}),
		Critical:      parseHex(t.Critical, rgba{0xBE, 0x12, 0x3C, 0xFF}),
		Unknown:       parseHex(t.Unknown, rgba{0x52, 0x52, 0x5B, 0xFF}),
		Claude:        parseHex(t.Claude, rgba{0xA9, 0x4F, 0x32, 0xFF}),
		Codex:         parseHex(t.Codex, rgba{0x08, 0x75, 0x67, 0xFF}),
		Cursor:        parseHex(t.Cursor, rgba{0x6D, 0x28, 0xD9, 0xFF}),
		Antigravity:   parseHex(t.Antigravity, rgba{0x17, 0x4E, 0xA6, 0xFF}),
		Period:        parseHex(t.Period, rgba{0x25, 0x27, 0x2B, 0xFF}),
		TextOnFill:    parseHex(t.TextOnFill, rgba{0xF8, 0xFA, 0xFC, 0xFF}),
		WarnBelow:     orDefault(c.WarnBelow, 50),
		CriticalBelow: orDefault(c.CriticalBelow, 20),
	}
}

func orDefault(v, d float64) float64 {
	if v <= 0 {
		return d
	}
	return v
}

// accent picks the colour for a remaining percentage.
func (p Palette) accent(st model.WindowStatus) rgba {
	if !st.Known {
		return p.Unknown
	}
	r := st.RemainingPercent()
	switch {
	case r < p.CriticalBelow:
		return p.Critical
	case r < p.WarnBelow:
		return p.Warn
	}
	return p.Good
}

// Options controls one render.
type Options struct {
	Theme   string
	Mode    config.DisplayMode
	Palette Palette
	// Scale is how many bitmap pixels one dot becomes.
	Scale int
}

// Icon is a rendered tray image plus the dot dimensions it was laid out at,
// which the macOS backend needs to compute the logical point size.
type Icon struct {
	Image *image.RGBA
	DotsW int
	DotsH int
}

// Cell is one independently labelled limit in a tray icon. Label can include
// both a service and a period (for example "CL 5H"), unlike the legacy Window
// API which labels only the period.
type Cell struct {
	// Service identifies the provider family and selects the CL/CX label and
	// colour. Period is the independently coloured 5H/WK/MO suffix. Label is a
	// compatibility fallback for callers that provide one unsplit caption.
	Service string
	Period  string
	Label   string
	// Profile abbreviates the account when more than one of a service is
	// drawn, so two Codex cells are not identical squares.
	Profile string
	// Keep the alert identity when Windows selects only a subset of cells.
	AccountID, AccountName string
	Status                 model.WindowStatus
}

// gaugeText is what goes inside (or in place of) the battery.
//
// Both "100" and "87%" are 11 dots wide, so they centre identically inside the
// 13-dot gauge; "100%" would not fit, hence the split.
func gaugeText(st model.WindowStatus) string {
	if !st.Known {
		return "?"
	}
	r := int(math.Round(st.RemainingPercent()))
	if r >= 100 {
		return "100"
	}
	return fmt.Sprintf("%d%%", r)
}

// percentText is the standalone form used when no battery is drawn.
func percentText(st model.WindowStatus) string {
	if !st.Known {
		return "?"
	}
	return fmt.Sprintf("%d%%", int(math.Round(st.RemainingPercent())))
}

// filledColumns converts a remaining percentage into gauge columns. A non-zero
// remainder always keeps at least one column lit so "nearly empty" stays
// visually distinct from "empty".
func filledColumns(st model.WindowStatus, width int) int {
	if !st.Known {
		return 0
	}
	r := st.RemainingPercent()
	n := int(math.Round(r / 100 * float64(width)))
	if n < 1 && r > 0 {
		n = 1
	}
	if n > width {
		n = width
	}
	return n
}

// drawBattery also fits the square tray by narrowing the case by one dot.
func drawBattery(c *canvas, x, y, width int, st model.WindowStatus, o Options, txt string) {
	accent := o.Palette.accent(st)
	c.strokeRect(x, y, width, batteryH, accent)
	c.fillRect(x+width, y+(batteryH-tipH)/2, tipW, tipH, accent)
	filled := filledColumns(st, width-2)
	c.fillRect(x+innerX, y+innerY, width-2, innerH, o.Palette.track(accent))
	c.fillRect(x+innerX, y+innerY, filled, innerH, accent)

	if o.Mode != config.ModeBoth {
		return
	}
	tx := x + (width-textWidth(txt))/2
	ty := y + innerY + (innerH-glyphH)/2
	drawText(c, tx, ty, txt, o.Palette.gaugeInk(c, accent))
}

// Strip renders the wide layout used on macOS: one cell per window, each a
// battery with its label above it.
func Strip(windows []model.Window, st map[model.Window]model.WindowStatus, o Options) *Icon {
	cells := make([]Cell, 0, len(windows))
	for _, w := range windows {
		s := st[w]
		s.Window = w
		cells = append(cells, Cell{Period: w.Label(), Status: s})
	}
	return StripCells(cells, o)
}

// StripCells renders explicitly labelled provider/limit cells on macOS.
func StripCells(items []Cell, o Options) *Icon {
	if len(items) == 0 {
		return &Icon{Image: image.NewRGBA(image.Rect(0, 0, 1, 1)), DotsW: 1, DotsH: 1}
	}

	o = themed(o)
	cells := make([]*canvas, 0, len(items))
	counts := map[[2]string]int{}
	for _, item := range items {
		counts[[2]string{item.Service, item.Profile}]++
	}
	for _, item := range items {
		opt := o
		// Keep period labels where a short name alone would be ambiguous.
		if opt.Theme == "compact" && counts[[2]string{item.Service, item.Profile}] > 1 {
			opt.Theme = "minimal"
		}
		cells = append(cells, stripCellCanvas(item, opt))
	}

	totalW, totalH := 0, 0
	for i, cell := range cells {
		if i > 0 {
			totalW += cellGap
		}
		totalW += cell.w
		if cell.h > totalH {
			totalH = cell.h
		}
	}

	out := newCanvas(totalW, totalH)
	x := 0
	for i, cell := range cells {
		if i > 0 {
			x += cellGap
		}
		out.blit(cell, x, 0)
		x += cell.w
	}
	return &Icon{Image: out.toImage(o.Scale), DotsW: out.w, DotsH: out.h}
}

func stripCellCanvas(item Cell, o Options) *canvas {
	service, period := cellLabels(item)
	label := service + period
	st := item.Status
	labelW := textWidth(label)
	if o.Theme == "side" && o.Mode != config.ModePercent {
		const offset = 11
		txt := percentText(st)
		w := labelW
		y := (16 - glyphH) / 2
		if o.Mode == config.ModeBoth {
			w, y = max(w, textWidth(txt)), 1
		}
		c := newCanvas(offset+w, 16)
		drawUpright(c, 0, 9, st, o.Palette)
		drawCellLabel(c, offset+(w-labelW)/2, y, service, period, item.Service, o.Palette)
		if o.Mode == config.ModeBoth {
			drawText(c, offset+(w-textWidth(txt))/2, 10, txt, solid(o.Palette.accent(st)))
		}
		return c
	}
	if o.Theme == "compact" || o.Theme == "minimal" || (o.Theme == "blocks" && o.Mode != config.ModePercent) {
		txt := gaugeText(st)
		w := max(labelW, textWidth(txt))
		if o.Theme == "blocks" {
			w = max(w, 19)
		}
		if o.Theme == "compact" && service != "" {
			period = ""
			labelW = textWidth(service)
			if o.Mode == config.ModeBattery {
				w = labelW
			} else {
				w = max(labelW, textWidth(strings.TrimSuffix(txt, "%")))
			}
			txt = strings.TrimSuffix(txt, "%")
		}
		c := newCanvas(w, 16)
		drawCellLabel(c, (w-labelW)/2, 0, service, period, item.Service, o.Palette)
		accent := o.Palette.accent(st)
		if o.Mode != config.ModeBattery {
			drawText(c, (w-textWidth(txt))/2, 7, txt, solid(accent))
		}
		if o.Theme == "blocks" {
			y := 13
			if o.Mode == config.ModeBattery {
				y = 7
			}
			drawBlocks(c, y, 16-y, st, o.Palette)
		} else if o.Mode != config.ModePercent {
			h := 2
			if o.Mode == config.ModeBattery {
				h = 7
			}
			c.fillRect(0, 16-h, w, h, o.Palette.track(accent))
			c.fillRect(0, 16-h, filledColumns(st, w), h, accent)
		}
		return c
	}

	var artW, artH int
	if o.Mode == config.ModePercent {
		artW, artH = textWidth(percentText(st)), glyphH
	} else {
		artW, artH = batteryW, batteryH
	}

	cellW := artW
	if labelW > cellW {
		cellW = labelW
	}
	c := newCanvas(cellW, labelH+labelGap+artH)

	drawCellLabel(c, (cellW-labelW)/2, 0, service, period, item.Service, o.Palette)

	ax, ay := (cellW-artW)/2, labelH+labelGap
	if o.Mode == config.ModePercent {
		drawText(c, ax, ay, percentText(st), solid(o.Palette.accent(st)))
	} else {
		drawBattery(c, ax, ay, bodyW, st, o, gaugeText(st))
	}
	return c
}

func cellLabels(item Cell) (string, string) {
	if item.Period == "" {
		return "", item.Label
	}
	// With a profile there is no room for both the two-letter service and the
	// two-character period, so the profile takes the service's place: which
	// account it is matters more here, and the colour still says the service.
	if item.Profile != "" {
		return strings.ToUpper(item.Profile), item.Period
	}
	switch item.Service {
	case model.SourceClaudeCode:
		return "CL", item.Period
	case model.SourceCodex:
		return "CX", item.Period
	case model.SourceCursor:
		return "CU", item.Period
	case model.SourceAntigravity:
		return "AG", item.Period
	default:
		return "", item.Period
	}
}

func drawCellLabel(c *canvas, x, y int, service, period, source string, p Palette) {
	if service != "" {
		col := p.Period
		switch source {
		case model.SourceClaudeCode:
			col = p.Claude
		case model.SourceCodex:
			col = p.Codex
		case model.SourceCursor:
			col = p.Cursor
		case model.SourceAntigravity:
			col = p.Antigravity
		}
		drawText(c, x, y, service, solid(col))
		x += textWidth(service) + glyphGap
	}
	if period != "" {
		drawText(c, x, y, period, solid(p.Period))
	}
}

// Square geometry for Windows, whose tray icons are a fixed square with no room
// for a caption.
const squareDots = 16

// Square renders the layout used on Windows. "stack" shows one thin bar per
// window; "single" shows the most constrained window as one battery.
func Square(windows []model.Window, st map[model.Window]model.WindowStatus, o Options, layout string) *Icon {
	items := make([]Cell, 0, len(windows))
	for _, w := range windows {
		s := st[w]
		s.Window = w
		items = append(items, Cell{Label: w.Label(), Status: s})
	}
	return SquareCells(items, o, layout)
}

// SquareCells draws one gauge or a set of bars on the Windows tray grid.
func SquareCells(items []Cell, o Options, layout string) *Icon {
	o = themed(o)
	c := newCanvas(squareDots, squareDots)
	if len(items) == 0 {
		return &Icon{Image: c.toImage(o.Scale), DotsW: squareDots, DotsH: squareDots}
	}
	if len(items) > 1 && layout != "single" {
		drawSquareStack(c, items, o)
	} else {
		drawSquareSingle(c, mostConstrainedCells(items), o)
	}
	return &Icon{Image: c.toImage(o.Scale), DotsW: squareDots, DotsH: squareDots}
}

func drawSquareStack(c *canvas, items []Cell, o Options) {
	n := len(items)
	gap := 2
	if n > 3 {
		gap = 1
	}
	barH := (squareDots - gap*(n-1)) / n
	if barH < 1 {
		barH = 1
	}
	totalH := n*barH + gap*(n-1)
	y := (squareDots - totalH) / 2

	for i, item := range items {
		s := item.Status
		accent := o.Palette.accent(s)
		track := o.Palette.track(accent)
		switch {
		case o.Theme == "columns":
			drawUpright(c, i*(barH+gap), barH, s, o.Palette)
		case o.Theme == "blocks":
			drawBlocks(c, y, barH, s, o.Palette)
		case o.Theme == "compact":
			top := y + (barH-2)/2
			c.fillRect(0, top, squareDots, 2, track)
			c.fillRect(0, top, filledColumns(s, squareDots), 2, accent)
		case barH < 3 || o.Theme == "minimal":
			c.fillRect(0, y, squareDots, barH, track)
			c.fillRect(0, y, filledColumns(s, squareDots), barH, accent)
		default:
			c.strokeRect(0, y, squareDots, barH, accent)
			c.fillRect(1, y+1, squareDots-2, barH-2, track)
			c.fillRect(1, y+1, filledColumns(s, squareDots-2), barH-2, accent)
		}
		y += barH + gap
	}
}

func drawSquareSingle(c *canvas, st model.WindowStatus, o Options) {
	col := o.Palette.accent(st)
	txt := strings.TrimSuffix(gaugeText(st), "%")
	if o.Mode == config.ModePercent {
		if o.Theme != "minimal" {
			txt = percentText(st)
		}
		drawText(c, (squareDots-textWidth(txt))/2, (squareDots-glyphH)/2, txt, solid(col))
		return
	}
	switch o.Theme {
	case "minimal", "compact", "blocks":
		y := 10
		if o.Mode == config.ModeBattery {
			y = 2
		} else {
			drawText(c, (squareDots-textWidth(txt))/2, 3, txt, solid(col))
		}
		if o.Theme == "blocks" {
			drawBlocks(c, y, 14-y, st, o.Palette)
		} else {
			c.fillRect(0, y, squareDots, 14-y, o.Palette.track(col))
			c.fillRect(0, y, filledColumns(st, squareDots), 14-y, col)
		}
	case "vertical":
		drawUpright(c, 1, 14, st, o.Palette)
		if o.Mode == config.ModeBoth {
			drawText(c, (squareDots-textWidth(txt))/2, 6, txt, o.Palette.gaugeInk(c, col))
		}
	case "ring":
		drawRing(c, st, o.Palette)
		if o.Mode == config.ModeBoth {
			drawText(c, (squareDots-textWidth(txt))/2, 5, txt, solid(col))
		}
	default:
		drawBattery(c, 0, (squareDots-batteryH)/2, squareDots-tipW, st, o, txt)
	}
}

// mostConstrained returns the window with the least remaining capacity, which
// is the one worth showing when there is only room for one.
func mostConstrained(windows []model.Window, st map[model.Window]model.WindowStatus) model.WindowStatus {
	items := make([]Cell, 0, len(windows))
	for _, w := range windows {
		s := st[w]
		s.Window = w
		items = append(items, Cell{Status: s})
	}
	return mostConstrainedCells(items)
}

func mostConstrainedCells(items []Cell) model.WindowStatus {
	var best model.WindowStatus
	found := false
	for _, item := range items {
		s := item.Status
		if !s.Known {
			continue
		}
		if !found || s.UsedPercent > best.UsedPercent {
			best, found = s, true
		}
	}
	if !found && len(items) > 0 {
		return items[0].Status
	}
	return best
}

func themed(o Options) Options {
	if o.Theme == "lcd" {
		p := &o.Palette
		ink := rgba{44, 76, 32, 255}
		bg := rgba{202, 231, 146, 255}
		if p.Period.G > 130 {
			ink, bg = bg, ink
		}
		p.Good, p.Warn, p.Critical, p.Unknown = ink, ink, ink, ink
		p.Claude, p.Codex, p.Cursor, p.Antigravity, p.Period = ink, ink, ink, ink, ink
		p.TextOnFill = bg
	}
	return o
}
