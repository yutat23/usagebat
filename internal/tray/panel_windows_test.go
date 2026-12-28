package tray

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tailscale/win"
)

func TestPanelBounds(t *testing.T) {
	desktop := win.RECT{Right: 1920, Bottom: 1040}
	for _, tt := range []struct {
		name   string
		work   win.RECT
		dpi    uint32
		anchor win.POINT
		height int32
		widget bool
		saved  widgetFrame
		want   win.RECT
	}{
		{
			name: "bottom taskbar", work: desktop, dpi: 96, anchor: win.POINT{X: 1900, Y: 1060},
			want: win.RECT{Left: 1508, Top: 427, Right: 1912, Bottom: 1032},
		},
		{
			name: "top taskbar on scaled left display", dpi: 192,
			work: win.RECT{Left: -2560, Top: 80, Bottom: 1440}, anchor: win.POINT{X: -2540, Y: 40},
			want: win.RECT{Left: -2544, Top: 96, Right: -1736, Bottom: 1306},
		},
		{
			name: "short work area", dpi: 144, work: win.RECT{Right: 960, Bottom: 600},
			anchor: win.POINT{X: 480, Y: 580}, want: win.RECT{Left: 177, Top: 12, Right: 783, Bottom: 588},
		},
		{
			name: "fitted above bottom taskbar", work: desktop, dpi: 96, anchor: win.POINT{X: 1900, Y: 1060}, height: 300,
			want: win.RECT{Left: 1508, Top: 732, Right: 1912, Bottom: 1032},
		},
		{
			name: "fitted below top taskbar", dpi: 96, work: win.RECT{Top: 40, Right: 1920, Bottom: 1080},
			anchor: win.POINT{X: 960, Y: 20}, height: 300, want: win.RECT{Left: 758, Top: 48, Right: 1162, Bottom: 348},
		},
		{
			name: "first widget centered", work: desktop, dpi: 96, widget: true,
			want: win.RECT{Left: 775, Top: 305, Right: 1145, Bottom: 735},
		},
		{
			name: "restore at new scale", work: desktop, dpi: 192, widget: true,
			saved: widgetFrame{508, 72, 330, 465}, want: win.RECT{Left: 508, Top: 72, Right: 1168, Bottom: 1002},
		},
		{
			name: "disconnected monitor", work: desktop, dpi: 96, widget: true,
			saved: widgetFrame{-1600, 2000, 330, 465}, want: win.RECT{Left: 0, Top: 575, Right: 330, Bottom: 1040},
		},
		{
			name: "clamp persisted dimensions", work: desktop, dpi: 96, widget: true,
			saved: widgetFrame{100, 30, 2, 3000}, want: win.RECT{Left: 100, Top: 0, Right: 366, Bottom: 1040},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			height := tt.height
			if height == 0 {
				height = popupMaxHeight
			}
			if got := panelBounds(tt.work, tt.dpi, tt.anchor, height, tt.widget, tt.saved); got != tt.want {
				t.Fatalf("bounds = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestFittedHeight(t *testing.T) {
	for _, dpi := range []uint32{96, 120, 144, 168, 192} {
		if low, high := fittedHeight(1, dpi), fittedHeight(5000, dpi); low != popupMinHeight || high != popupMaxHeight {
			t.Fatalf("limits at %d dpi = %d, %d", dpi, low, high)
		}
		for h := pixels(popupMinHeight, dpi); h <= pixels(popupMaxHeight, dpi); h++ {
			if got := pixels(fittedHeight(h, dpi), dpi); got < h || got > h+2 {
				t.Fatalf("height %d at %d dpi became %d", h, dpi, got)
			}
		}
	}
}

func TestLoadWidgetFrame(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("LOCALAPPDATA", dir)
	if err := os.Mkdir(filepath.Join(dir, "usagebat"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		data string
		want widgetFrame
	}{
		{`{"X":-1300,"Y":120,"Width":340,"Height":400}`, widgetFrame{-1300, 120, 340, 400}},
		{`{"X":-1300,"Width":340,"Height":-1}`, widgetFrame{}},
		{`{"X":-1300,"Width":340,"Height":400`, widgetFrame{}},
	} {
		if err := os.WriteFile(filepath.Join(dir, "usagebat", "widget.json"), []byte(tt.data), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadWidgetFrame(); got != tt.want {
			t.Errorf("load %q = %+v, want %+v", tt.data, got, tt.want)
		}
	}
}

func TestPanelNavigation(t *testing.T) {
	const page = "http://127.0.0.1:1234/planner/widget"
	p := panel{target: page + "?t=example"}
	for _, target := range []string{p.target, page} {
		if !p.allowsNavigation(target) {
			t.Errorf("blocked initial page or cookie redirect %q", target)
		}
	}
	for _, target := range []string{
		"", page + "/extra", page + "?t=other", "http://127.0.0.1:1234/planner/dashboard",
		"http://127.0.0.1:1235/planner/widget", "https://example.com/", "file:///C:/document.html",
	} {
		if p.allowsNavigation(target) {
			t.Errorf("allowed navigation to %q", target)
		}
	}
}

func TestOpenPanelWithoutTrayRequestsBrowserFallback(t *testing.T) {
	if err := OpenPanel("http://127.0.0.1:1234/planner/popup", false); err == nil {
		t.Fatal("missing dispatcher did not return an error")
	}
}
