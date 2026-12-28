package tray

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"github.com/tailscale/win"
	"github.com/yutat23/usagebat/internal/webui"
	"golang.org/x/sys/windows"
)

func runScript(t *testing.T, p *panel, script string) {
	t.Helper()
	const executeScript = 29
	view, err := p.controller.get(getWebView)
	if err != nil {
		t.Fatal(err)
	}
	defer view.Release()
	text, err := windows.UTF16PtrFromString(script)
	if err != nil {
		t.Fatal(err)
	}
	if err := view.call(executeScript, uintptr(unsafe.Pointer(text)), 0); err != nil {
		t.Fatal(err)
	}
}

// This test opens real windows. Opt in on an interactive Windows desktop
// with USAGEBAT_WEBVIEW2_TEST set to an absolute scratch directory.
func TestWebViewPanels(t *testing.T) {
	dir := os.Getenv("USAGEBAT_WEBVIEW2_TEST")
	if dir == "" {
		t.Skip("set USAGEBAT_WEBVIEW2_TEST to a scratch directory to run the WebView2 test")
	}
	if !filepath.IsAbs(dir) {
		t.Fatal("expected an absolute scratch directory")
	}
	var reads atomic.Int32
	mux := http.NewServeMux()
	webui.PlannerViews(mux)
	mux.HandleFunc("GET /planner/data", func(w http.ResponseWriter, _ *http.Request) {
		reads.Add(1)
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"lang":"en","prefs":{"theme":"minimal"},"report":{"accounts":[]},"plans":[],"jobs":[]}`)
	})
	server := webui.Server{Panel: mux}
	base, err := server.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	closePanels := preparePanels()
	defer closePanels()
	// Stand in for systray's message loop on the thread that owns COM.
	pump := func(done func() bool) {
		t.Helper()
		deadline := time.Now().Add(40 * time.Second)
		for !done() {
			if time.Now().After(deadline) {
				t.Fatal("timed out waiting for WebView2")
			}
			var msg win.MSG
			if win.PeekMessage(&msg, 0, 0, 0, win.PM_REMOVE) {
				win.TranslateMessage(&msg)
				win.DispatchMessage(&msg)
			} else {
				time.Sleep(5 * time.Millisecond)
			}
		}
	}
	request := func(name string) error {
		t.Helper()
		target := strings.Replace(base, "/?t=", "/planner/"+name+"?t=", 1)
		result := make(chan error, 1)
		go func() { result <- OpenPanel(target, name == "widget") }()
		pump(func() bool { return len(result) > 0 })
		return <-result
	}
	open := func(name string) *panel {
		t.Helper()
		if err := request(name); err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		for hwnd, p := range panels {
			if p.widget == (name == "widget") && win.IsWindowVisible(hwnd) && p.controller != nil {
				return p
			}
		}
		t.Fatalf("%s has no visible WebView2 host", name)
		return nil
	}

	// A failed initialization must not bring down the tray or leave a
	// blank topmost window over the browser fallback.
	t.Setenv("LOCALAPPDATA", "")
	if err := request("widget"); err == nil || len(panels) != 0 {
		t.Fatal("startup failure did not request fallback and clean up the host")
	}
	t.Setenv("LOCALAPPDATA", dir)
	widget := open("widget")
	pump(func() bool { return reads.Load() >= 1 })
	style := win.GetWindowLong(widget.hwnd, win.GWL_EXSTYLE)
	if style&win.WS_EX_TOPMOST == 0 || style&win.WS_EX_TOOLWINDOW == 0 {
		t.Errorf("widget extended style = %#x", style)
	}
	if open("widget") != widget || len(panels) != 1 {
		t.Fatal("pinning twice opened a second widget")
	}
	popup := open("popup")
	pump(func() bool { return reads.Load() >= 2 })
	if win.GetWindowLong(popup.hwnd, win.GWL_STYLE)&win.WS_CAPTION != 0 {
		t.Error("quick view has a title bar")
	}
	// Quick view follows the page height, up to its limit, from a fixed edge.
	frame := func() (r win.RECT) {
		win.GetWindowRect(popup.hwnd, &r)
		return r
	}
	scale := win.GetDpiForWindow(popup.hwnd)
	placed, err := popup.placement()
	if err != nil {
		t.Fatal(err)
	}
	atBottom := placed.Top < popup.anchor.Y
	for _, tt := range []struct{ page, want int32 }{{400, 400}, {2000, popupMaxHeight}, {300, 300}, {100, popupMinHeight}} {
		before := frame()
		runScript(t, popup, fmt.Sprintf("document.querySelector('main').style.height='%dpx'", tt.page))
		pump(func() bool { return popupHeight == tt.want })
		r := frame()
		if limit, _ := popup.placement(); r != limit || r.Height() > pixels(tt.want, scale) {
			t.Errorf("page height %d: frame = %+v, want %+v", tt.page, r, limit)
		}
		if atBottom && r.Bottom != before.Bottom || !atBottom && r.Top != before.Top {
			t.Errorf("page height %d moved the edge next to the tray: %+v to %+v", tt.page, before, r)
		}
	}
	win.SendMessage(popup.hwnd, win.WM_ACTIVATE, win.WA_INACTIVE, 0)
	pump(func() bool { return !win.IsWindowVisible(popup.hwnd) })
	if !win.IsWindowVisible(widget.hwnd) {
		t.Error("dismissing quick view also dismissed the widget")
	}
	dpi := win.GetDpiForWindow(widget.hwnd)
	if !win.SetWindowPos(widget.hwnd, 0, 0, 0, pixels(320, dpi), pixels(300, dpi),
		win.SWP_NOMOVE|win.SWP_NOZORDER|win.SWP_NOACTIVATE) {
		t.Fatal("resize widget")
	}
	win.SendMessage(widget.hwnd, win.WM_EXITSIZEMOVE, 0, 0)
	if saved := loadWidgetFrame(); saved.Width != 320 || saved.Height != 300 {
		t.Errorf("widget frame after resize = %+v", saved)
	}
	win.SendMessage(widget.hwnd, win.WM_CLOSE, 0, 0)
	if win.IsWindowVisible(widget.hwnd) || open("widget") != widget {
		t.Fatal("widget was not hidden and reused on immediate reopen")
	}
	const getVisible, getBounds = 3, 5
	var visible int32
	var bounds, client win.RECT
	if err := widget.controller.call(getVisible, uintptr(unsafe.Pointer(&visible))); err != nil || visible == 0 {
		t.Fatalf("WebView2 is hidden after reopen: %v", err)
	}
	if err := widget.controller.call(getBounds, uintptr(unsafe.Pointer(&bounds))); err != nil ||
		!win.GetClientRect(widget.hwnd, &client) || bounds != client {
		t.Errorf("WebView2 bounds = %+v, want client area %+v: %v", bounds, client, err)
	}
	win.SendMessage(widget.hwnd, win.WM_CLOSE, 0, 0)
	win.SendMessage(widget.hwnd, win.WM_TIMER, panelIdleTimer, 0)
	if widget.hwnd != 0 || widget.controller != nil {
		t.Error("idle widget was not released")
	}
}
