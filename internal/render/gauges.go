package render

import (
	"math"

	"github.com/yutat23/usagebat/internal/model"
)

// The unused part of a gauge is light on light bars and dark on dark bars.
func (p Palette) track(accent rgba) rgba { return mix(accent, p.TextOnFill, 0.62) }

// Flip the ink as a digit crosses from the fill onto the empty track.
func (p Palette) gaugeInk(c *canvas, accent rgba) func(int, int) rgba {
	return func(x, y int) rgba {
		if c.px[y*c.w+x] == accent {
			return p.TextOnFill
		}
		return p.Period
	}
}

// Five discrete blocks with a one-dot gap, centred on either icon grid.
func drawBlocks(c *canvas, y, h int, st model.WindowStatus, p Palette) {
	const n = 5
	w := (c.w+1)/n - 1
	x := (c.w - (n*(w+1) - 1)) / 2
	col := p.accent(st)
	filled := filledColumns(st, n)
	for i := 0; i < n; i++ {
		if i == filled {
			col = p.track(col)
		}
		c.fillRect(x+i*(w+1), y, w, h, col)
	}
}

// drawUpright fills from the bottom. Several narrow batteries fit side by
// side in a square, in the same order as the horizontal bars.
func drawUpright(c *canvas, x, w int, st model.WindowStatus, p Palette) {
	col := p.accent(st)
	inset := (w + 2) / 4
	tip := w - 2*inset
	c.fillRect(x+inset, 0, tip, 2, col)
	c.strokeRect(x, 2, w, c.h-2, col)
	filled := filledColumns(st, c.h-4)
	c.fillRect(x+1, 3, w-2, c.h-4, p.track(col))
	c.fillRect(x+1, c.h-1-filled, w-2, filled, col)
}

// drawRing starts at twelve o'clock and sweeps clockwise. The centre
// stays clear for up to three digits.
func drawRing(c *canvas, st model.WindowStatus, p Palette) {
	col := p.accent(st)
	empty := p.track(col)
	const centre = (squareDots - 1) / 2.0
	turn := 0.0
	if st.Known {
		turn = st.RemainingPercent() / 100
	}
	for y := 0; y < squareDots; y++ {
		for x := 0; x < squareDots; x++ {
			dx, dy := float64(x)-centre, float64(y)-centre
			if r2 := dx*dx + dy*dy; r2 < 36 || r2 > 64 {
				continue
			}
			angle := math.Atan2(dx, -dy) / (2 * math.Pi)
			if angle < 0 {
				angle++
			}
			// No dot lies exactly at twelve o'clock on an even grid.
			first := x == squareDots/2 && y == 0
			if angle < turn || (first && turn > 0) {
				c.set(x, y, col)
			} else {
				c.set(x, y, empty)
			}
		}
	}
}
