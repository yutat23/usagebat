package tray

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Window positions use virtual desktop coordinates (possibly negative).
// Sizes are in 96-dpi units so a saved widget follows display scaling.
type widgetFrame struct {
	X, Y, Width, Height int32
}

func panelCacheDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "usagebat"), nil
}

func loadWidgetFrame() (f widgetFrame) {
	if dir, err := panelCacheDir(); err == nil {
		data, err := os.ReadFile(filepath.Join(dir, "widget.json"))
		if err == nil && json.Unmarshal(data, &f) == nil && f.Width > 0 && f.Height > 0 {
			return f
		}
	}
	return widgetFrame{}
}

func saveWidgetFrame(hwnd win.HWND) {
	dir, err := panelCacheDir()
	var r win.RECT
	dpi := win.GetDpiForWindow(hwnd)
	if err != nil || dpi == 0 || !win.GetWindowRect(hwnd, &r) {
		return
	}
	f := widgetFrame{r.Left, r.Top, win.MulDiv(r.Width(), 96, int32(dpi)), win.MulDiv(r.Height(), 96, int32(dpi))}
	if data, err := json.Marshal(f); err == nil && os.MkdirAll(dir, 0700) == nil {
		_ = os.WriteFile(filepath.Join(dir, "widget.json"), data, 0600)
	}
}

func pixels(n int32, dpi uint32) int32 {
	return win.MulDiv(n, int32(dpi), 96)
}

func widgetMinimum(dpi uint32) win.POINT {
	return win.POINT{X: pixels(266, dpi), Y: pixels(160, dpi)}
}

// Quick view follows its content between these heights, in 96-dpi units. The
// lower bound keeps the forecast panel usable; taller content scrolls.
const popupMinHeight, popupMaxHeight = 240, 605

// popupHeight keeps the last height so Quick view does not visibly shrink each
// time it opens. Only the tray thread uses it.
var popupHeight int32 = popupMaxHeight

// fittedHeight rounds up so that scaling back never cuts off the last pixel.
func fittedHeight(height int32, dpi uint32) int32 {
	units := (int64(height)*96 + int64(dpi) - 1) / int64(dpi)
	return int32(max(popupMinHeight, min(popupMaxHeight, units)))
}

func panelBounds(work win.RECT, dpi uint32, anchor win.POINT, height int32, widget bool, saved widgetFrame) win.RECT {
	gap := min(pixels(8, dpi), (work.Width()-1)/2, (work.Height()-1)/2)
	w, h := pixels(404, dpi), pixels(height, dpi)
	x, y := anchor.X-w/2, anchor.Y-gap-h
	if y < work.Top && anchor.Y < work.Top+work.Height()/2 {
		y = anchor.Y + gap
	}
	if widget {
		w, h = pixels(370, dpi), pixels(430, dpi)
		x, y = work.Left+(work.Width()-w)/2, work.Top+(work.Height()-h)/2
		if saved.Width > 0 && saved.Height > 0 {
			s := widgetMinimum(dpi)
			w, h = max(s.X, pixels(saved.Width, dpi)), max(s.Y, pixels(saved.Height, dpi))
			x, y = saved.X, saved.Y
		}
		gap = 0
	}
	w, h = min(w, work.Width()-gap*2), min(h, work.Height()-gap*2)
	x = max(work.Left+gap, min(x, work.Right-gap-w))
	y = max(work.Top+gap, min(y, work.Bottom-gap-h))
	return win.RECT{Left: x, Top: y, Right: x + w, Bottom: y + h}
}

var monitorFromRect = panelUser32.NewProc("MonitorFromRect")

func (p *panel) placement() (win.RECT, error) {
	var saved widgetFrame
	x, y := p.anchor.X, p.anchor.Y
	if p.widget {
		saved = loadWidgetFrame()
		if saved.Width > 0 {
			x, y = saved.X, saved.Y
		}
	}
	// MonitorFromRect also handles a saved position on a disconnected display.
	point := win.RECT{Left: x, Top: y, Right: x + 1, Bottom: y + 1}
	monitor, _, _ := monitorFromRect.Call(uintptr(unsafe.Pointer(&point)), win.MONITOR_DEFAULTTONEAREST)
	var info win.MONITORINFO
	info.CbSize = uint32(unsafe.Sizeof(info))
	if !win.GetMonitorInfo(win.HMONITOR(monitor), &info) {
		return win.RECT{}, errors.New("no display for panel")
	}
	var dpi, dpiY uint32
	if win.FAILED(win.GetDpiForMonitor(win.HMONITOR(monitor), win.MDT_EFFECTIVE_DPI, &dpi, &dpiY)) || dpi == 0 {
		dpi = 96
	}
	return panelBounds(info.RcWork, dpi, p.anchor, popupHeight, p.widget, saved), nil
}

func (p *panel) createWindow() error {
	style := uint32(win.WS_POPUP | win.WS_CLIPCHILDREN)
	if p.widget {
		style |= win.WS_CAPTION | win.WS_SYSMENU | win.WS_THICKFRAME
	}
	bounds, err := p.placement()
	if err != nil {
		return err
	}
	p.hwnd = win.CreateWindowEx(win.WS_EX_TOOLWINDOW|win.WS_EX_TOPMOST, panelClass, panelTitle, style,
		bounds.Left, bounds.Top, bounds.Width(), bounds.Height(), 0, 0, win.GetModuleHandle(nil), nil)
	if p.hwnd == 0 {
		return errors.New("could not create panel window")
	}
	p.applyAppearance()
	return nil
}

func (p *panel) applyAppearance() {
	corners := int32(win.DWMWCP_ROUND)
	win.DwmSetWindowAttribute(p.hwnd, win.DWMWA_WINDOW_CORNER_PREFERENCE, unsafe.Pointer(&corners), 4)
	if p.widget {
		if key, err := registry.OpenKey(registry.CURRENT_USER, personalizeKey, registry.QUERY_VALUE); err == nil {
			defer key.Close()
			light, _, err := key.GetIntegerValue("AppsUseLightTheme")
			dark := win.BoolToBOOL(err == nil && light == 0)
			win.DwmSetWindowAttribute(p.hwnd, win.DWMWA_USE_IMMERSIVE_DARK_MODE, unsafe.Pointer(&dark), 4)
		}
	}
}

func (p *panel) paintLoading() {
	var ps win.PAINTSTRUCT
	dc := win.BeginPaint(p.hwnd, &ps)
	defer win.EndPaint(p.hwnd, &ps)
	var rect win.RECT
	win.GetClientRect(p.hwnd, &rect)
	label, _ := windows.UTF16PtrFromString("usagebat …")
	font := win.LOGFONT{LfHeight: -pixels(16, win.GetDpiForWindow(p.hwnd)), LfWeight: win.FW_SEMIBOLD}
	copy(font.LfFaceName[:], windows.StringToUTF16("Segoe UI"))
	if f := win.HGDIOBJ(win.CreateFontIndirect(&font)); f != 0 {
		defer win.DeleteObject(f)
		defer win.SelectObject(dc, win.SelectObject(dc, f))
	}
	win.SetBkMode(dc, win.TRANSPARENT)
	win.SetTextColor(dc, win.COLORREF(win.GetSysColor(win.COLOR_GRAYTEXT)))
	win.DrawTextEx(dc, label, -1, &rect, win.DT_CENTER|win.DT_VCENTER|win.DT_SINGLELINE, nil)
}
