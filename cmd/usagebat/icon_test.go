package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/yutat23/usagebat/internal/config"
	"github.com/yutat23/usagebat/internal/model"
	"github.com/yutat23/usagebat/internal/render"
	"github.com/yutat23/usagebat/internal/tray"
	"github.com/yutat23/usagebat/internal/webui"
)

func TestIconChoicesAndPreviewsMatchTray(t *testing.T) {
	sources := []model.SourceStatus{
		{ID: model.SourceClaudeCode, Windows: map[model.Window]model.WindowStatus{model.Window5h: {Known: true, UsedPercent: 30}}},
		{ID: model.SourceCodex, Windows: map[model.Window]model.WindowStatus{model.WindowWeekly: {Known: true, UsedPercent: 75}}},
	}
	tests := []struct {
		name          string
		layout        tray.Layout
		count         int
		windowsLayout string
		mode          config.DisplayMode
		key, selected string
	}{
		{"menu bar", tray.LayoutStrip, 2, "stack", config.ModeBoth, config.MacStyleKey, "side"},
		{"automatic single", tray.LayoutSquare, 1, "stack", config.ModeBoth, config.WindowsStyleKey, "ring"},
		{"tightest", tray.LayoutSquare, 2, "single", config.ModeBattery, config.WindowsStyleKey, "ring"},
		{"stack", tray.LayoutSquare, 2, "stack", config.ModePercent, config.WindowsStackStyleKey, "columns"},
		{"percent", tray.LayoutSquare, 2, "single", config.ModePercent, config.WindowsStyleKey, "pixel"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.Language = "ja"
			cfg.Icon.MacStyle, cfg.Icon.WindowsStyle, cfg.Icon.WindowsStackStyle = "side", "ring", "columns"
			cfg.Icon.WindowsLayout, cfg.DisplayMode = tc.windowsLayout, tc.mode
			cfg.Planner.Theme = "lcd"
			snap := &model.Snapshot{Sources: sources[:tc.count]}
			a := &app{cfg: cfg, backend: &stubBackend{layout: tc.layout}}
			a.snap.Store(snap)
			page := a.settingsPageLight()
			var choices, checked, modes int
			var size, layout bool
			for _, row := range allRows(page) {
				switch {
				case strings.HasPrefix(row.ID, idModePfx):
					modes++
				case strings.HasPrefix(row.ID, "setting:icon.dotSize="):
					size = true
				case strings.HasPrefix(row.ID, "setting:icon.windowsLayout="):
					layout = true
				case strings.HasPrefix(row.ID, "setting:icon."):
					choices++
					if !strings.HasPrefix(row.ID, "setting:"+tc.key+"=") {
						t.Errorf("wrong platform choice %q", row.ID)
					}
					if row.Checked {
						checked++
						if row.ID != settingChoice(tc.key, tc.selected) {
							t.Errorf("selected %q", row.ID)
						}
					}
				}
			}
			wantModes := 3
			if tc.key == config.WindowsStackStyleKey {
				wantModes = 0
			}
			if choices != len(config.IconStyles(tc.key, tc.mode)) || checked != 1 || modes != wantModes ||
				size != (tc.layout == tray.LayoutStrip) || layout != (tc.layout == tray.LayoutSquare) {
				t.Fatalf("choices=%d checked=%d modes=%d size=%v layout=%v", choices, checked, modes, size, layout)
			}

			// The live preview uses the same cells as the native PNG or ICO.
			cells := a.iconCells(cfg, snap)
			opts := render.Options{Theme: tc.selected, Mode: tc.mode, Palette: render.PaletteFrom(cfg.Colors, false), Scale: 3}
			want := render.StripCells(cells, opts)
			if tc.layout == tray.LayoutSquare {
				want = render.SquareCells(cells, opts, tc.windowsLayout)
			}
			previews := 0
			for _, section := range page.Sections {
				for _, row := range section.Rows {
					if row.Kind != webui.KindPreview {
						continue
					}
					previews++
					data, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(string(row.Image), "data:image/png;base64,"))
					if err != nil {
						t.Fatal(err)
					}
					img, err := png.Decode(bytes.NewReader(data))
					if err != nil {
						t.Fatal(err)
					}
					if tc.layout == tray.LayoutSquare && img.Bounds() != image.Rect(0, 0, 48, 48) {
						t.Errorf("wide Windows preview on %s: %v", section.CategoryID, img.Bounds())
					}
					if section.CategoryID == panelIcon && row.Group == "light" {
						expected, err := render.PNG(want.Image)
						if err != nil || !bytes.Equal(data, expected) {
							t.Errorf("preview mismatch: %v", err)
						}
					}
				}
			}
			if previews != 4 {
				t.Errorf("got %d previews, want both themes on both tabs", previews)
			}
			native := a.renderIcon(cfg, snap)
			var expected []byte
			var err error
			if tc.layout == tray.LayoutSquare {
				expected, err = render.ICO(func(size int) *image.RGBA { return render.ResizeNearest(want.Image, size) })
			} else {
				opts.Scale = cfg.Icon.PixelScale
				expected, err = render.PNG(render.StripCells(cells, opts).Image)
			}
			if err != nil || !bytes.Equal(native.Bytes, expected) {
				t.Errorf("native icon mismatch: %v", err)
			}
		})
	}
}
