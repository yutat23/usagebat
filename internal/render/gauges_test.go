package render

import (
	"bytes"
	"testing"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
)

func TestOfferedDesignsAreDistinct(t *testing.T) {
	cells := []Cell{
		{Service: model.SourceClaudeCode, Period: "5H", Status: known(25)},
		{Service: model.SourceCodex, Period: "WK", Status: known(67)},
		{Service: model.SourceCursor, Period: "MO", Status: known(92)},
	}
	for _, key := range []string{config.MacStyleKey, config.WindowsStyleKey, config.WindowsStackStyleKey} {
		for _, mode := range []config.DisplayMode{config.ModeBoth, config.ModeBattery, config.ModePercent} {
			for _, dark := range []bool{false, true} {
				seen := map[string]string{}
				for _, style := range config.IconStyles(key, mode) {
					opts := Options{Mode: mode, Theme: style, Palette: PaletteFrom(config.Default().Colors, dark)}
					var icon *Icon
					switch key {
					case config.MacStyleKey:
						icon = StripCells(cells, opts)
						if icon.DotsH > 18 {
							t.Errorf("%s exceeds menu bar height: %d", style, icon.DotsH)
						}
					case config.WindowsStyleKey:
						icon = SquareCells(cells, opts, "single")
					case config.WindowsStackStyleKey:
						icon = SquareCells(cells, opts, "stack")
					}
					if key != config.MacStyleKey && (icon.DotsW != 16 || icon.DotsH != 16) {
						t.Errorf("%s has incorrect tray size %v", style, icon.Image.Bounds())
					}
					pixels := string(icon.Image.Pix)
					if other, ok := seen[pixels]; ok {
						t.Errorf("%s, %s, dark=%v: %s and %s look identical", key, mode, dark, other, style)
					}
					seen[pixels] = style
				}
			}
		}
	}
}

func TestGaugeShowsLastFraction(t *testing.T) {
	for _, style := range config.IconStyles(config.WindowsStyleKey, config.ModeBattery) {
		draw := func(used float64) []byte {
			return SquareCells([]Cell{{Status: known(used)}}, Options{Mode: config.ModeBattery, Theme: style, Palette: testPalette()}, "single").Image.Pix
		}
		if bytes.Equal(draw(100), draw(99.99)) {
			t.Errorf("%s loses the last fraction of capacity", style)
		}
	}
}

func TestWindowsPercentOmitsBattery(t *testing.T) {
	for _, st := range []model.WindowStatus{known(0), known(99), known(100), {}} {
		p := testPalette()
		icon := SquareCells([]Cell{{Status: st}}, Options{Mode: config.ModePercent, Palette: p, Theme: "pixel"}, "single")
		expected := newCanvas(16, 16)
		txt := percentText(st)
		drawText(expected, (16-textWidth(txt))/2, 5, txt, solid(p.accent(st)))
		if !bytes.Equal(icon.Image.Pix, expected.toImage(1).Pix) {
			t.Errorf("expected just %q for %v", txt, st)
		}
	}
}

func TestStackAlwaysOmitsNumbers(t *testing.T) {
	cells := []Cell{{Status: known(20)}, {Status: known(68)}, {}}
	for _, style := range config.IconStyles(config.WindowsStackStyleKey, config.ModeBoth) {
		for _, count := range []int{2, 3} {
			draw := func(mode config.DisplayMode) []byte {
				return SquareCells(cells[:count], Options{Mode: mode, Theme: style, Palette: testPalette()}, "stack").Image.Pix
			}
			if !bytes.Equal(draw(config.ModeBoth), draw(config.ModeBattery)) || !bytes.Equal(draw(config.ModeBoth), draw(config.ModePercent)) {
				t.Errorf("mode changed %s for %d limits", style, count)
			}
		}
	}
}
