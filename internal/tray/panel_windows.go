package tray

import (
	"errors"
	"sync"
	"unsafe"

	"github.com/tailscale/win"
	"golang.org/x/sys/windows"
)

const (
	wmOpenPanel       = win.WM_APP + 1
	wmPanelReady      = win.WM_APP + 2
	wmPanelFailed     = win.WM_APP + 3
	wmPanelFit        = win.WM_APP + 4
	panelStartupTimer = 1
	panelIdleTimer    = 2
)

// systray pumps all messages on its locked thread. Only this queue is
// shared with the tray click and HTTP handler goroutines. The HWNDs and
// WebView2 objects below live entirely on that thread.
var panelRequests struct {
	sync.Mutex
	dispatcher win.HWND
	queue      []*panel
}

var (
	panelUser32   = windows.NewLazySystemDLL("user32.dll")
	panelClass, _ = windows.UTF16PtrFromString("usagebatPanel")
	panelTitle, _ = windows.UTF16PtrFromString("usagebat")
	panels        = make(map[win.HWND]*panel)
)

type panel struct {
	target string
	widget bool
	anchor win.POINT
	result chan error

	hwnd       win.HWND
	controller *webObject
	loadErr    error
}

// preparePanels runs before systray enters its message loop. Failure here
// leaves the tray usable and lets OpenPanel select the browser fallback.
// No browser process starts until the first panel is requested.
func preparePanels() func() {
	if win.FAILED(win.CoInitializeEx(nil, win.COINIT_APARTMENTTHREADED)) {
		return func() {}
	}
	wc := win.WNDCLASSEX{
		Style:         win.CS_DROPSHADOW,
		LpfnWndProc:   windows.NewCallback(panelWindowProc),
		HInstance:     win.GetModuleHandle(nil),
		HCursor:       win.LoadCursor(0, win.MAKEINTRESOURCE(win.IDC_ARROW)),
		HbrBackground: win.COLOR_WINDOW + 1,
		LpszClassName: panelClass,
	}
	wc.CbSize = uint32(unsafe.Sizeof(wc))
	if win.RegisterClassEx(&wc) == 0 {
		return win.CoUninitialize
	}
	dispatcher := win.CreateWindowEx(0, panelClass, nil, 0, 0, 0, 0, 0, win.HWND_MESSAGE, 0, wc.HInstance, nil)
	panelRequests.Lock()
	panelRequests.dispatcher = dispatcher
	panelRequests.Unlock()
	return func() {
		panelRequests.Lock()
		panelRequests.dispatcher = 0
		for _, req := range panelRequests.queue {
			req.resolve(nil)
		}
		panelRequests.queue = nil
		panelRequests.Unlock()
		for hwnd := range panels {
			win.DestroyWindow(hwnd)
		}
		win.DestroyWindow(dispatcher)
		panelUser32.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(panelClass)), uintptr(wc.HInstance))
		win.CoUninitialize()
	}
}

// OpenPanel returns an error only when the caller should open its URL in
// the default browser. Dismissing a panel during startup is a success.
func OpenPanel(target string, widget bool) error {
	p := &panel{target: target, widget: widget, result: make(chan error, 1)}
	result := p.result
	win.GetCursorPos(&p.anchor)
	panelRequests.Lock()
	if panelRequests.dispatcher == 0 || win.PostMessage(panelRequests.dispatcher, wmOpenPanel, 0, 0) == 0 {
		panelRequests.Unlock()
		return errors.New("native panel unavailable")
	}
	panelRequests.queue = append(panelRequests.queue, p)
	panelRequests.Unlock()
	return <-result
}

func dispatchPanel() {
	panelRequests.Lock()
	if len(panelRequests.queue) == 0 {
		panelRequests.Unlock()
		return
	}
	p := panelRequests.queue[0]
	panelRequests.queue[0] = nil
	panelRequests.queue = panelRequests.queue[1:]
	panelRequests.Unlock()
	for _, other := range panels {
		if other.widget != p.widget {
			continue
		}
		if other.target != p.target {
			// The local server restarted with a new port or session.
			win.DestroyWindow(other.hwnd)
			break
		}
		switch {
		case other.result == nil && !win.IsWindowVisible(other.hwnd):
			other.anchor = p.anchor
			if !other.reopen() {
				win.DestroyWindow(other.hwnd)
				continue
			}
		case p.widget:
			other.show()
		default:
			other.dismiss()
		}
		p.resolve(nil)
		return
	}

	if err := p.createWindow(); err != nil {
		p.resolve(err)
		return
	}
	panels[p.hwnd] = p
	if win.SetTimer(p.hwnd, panelStartupTimer, 30000, 0) == 0 {
		p.fail(errors.New("could not start panel timer"))
		return
	}
	if err := p.startWebView(); err != nil {
		p.fail(err)
		return
	}
	// Give immediate feedback and take focus while the tray click is
	// current. A cold runtime can take seconds to finish loading.
	p.show()
	win.UpdateWindow(p.hwnd)
}

func (p *panel) resolve(err error) {
	if p.result != nil {
		p.result <- err
		p.result = nil
	}
}

func (p *panel) fail(err error) {
	p.resolve(err)
	win.DestroyWindow(p.hwnd)
}

// Finish outside WebView2 callbacks. Moving focus or destroying a window
// can dispatch more messages before those callbacks have returned.
func (p *panel) loaded(err error) {
	if p.hwnd != 0 && p.result != nil {
		p.loadErr = err
		win.PostMessage(p.hwnd, wmPanelReady, 0, 0)
	}
}

func (p *panel) show() {
	win.ShowWindow(p.hwnd, win.SW_SHOW)
	win.SetForegroundWindow(p.hwnd)
}

// Closing the last WebView starts a browser shutdown. Keep it hidden
// briefly so a second tray click does not wait for that shutdown and
// another cold start. The idle timer releases it even if the tray stays
// running for weeks.
func (p *panel) dismiss() {
	if p.result != nil || p.controller == nil {
		win.DestroyWindow(p.hwnd)
		return
	}
	if win.IsWindowVisible(p.hwnd) {
		win.ShowWindow(p.hwnd, win.SW_HIDE)
		if p.controller.call(putVisible, 0) != nil || win.SetTimer(p.hwnd, panelIdleTimer, 10000, 0) == 0 {
			win.DestroyWindow(p.hwnd)
		}
	}
}

// fit follows the page height, given in device pixels. The edge next to the
// tray stays in place.
func (p *panel) fit(height int32) {
	dpi := win.GetDpiForWindow(p.hwnd)
	if p.widget || dpi == 0 {
		return
	}
	popupHeight = fittedHeight(height, dpi)
	if r, err := p.placement(); err == nil {
		win.SetWindowPos(p.hwnd, 0, r.Left, r.Top, r.Width(), r.Height(), win.SWP_NOACTIVATE|win.SWP_NOZORDER)
	}
}

func (p *panel) reopen() bool {
	win.KillTimer(p.hwnd, panelIdleTimer)
	r, err := p.placement()
	if err != nil || !win.SetWindowPos(p.hwnd, win.HWND_TOPMOST, r.Left, r.Top, r.Width(), r.Height(), win.SWP_NOACTIVATE) {
		return false
	}
	if p.controller.call(putVisible, 1) != nil {
		return false
	}
	p.show()
	return true
}

func panelWindowProc(hwnd win.HWND, msg uint32, wParam, lParam uintptr) uintptr {
	if msg == wmOpenPanel {
		dispatchPanel()
		return 0
	}
	if p := panels[hwnd]; p != nil {
		switch msg {
		case wmPanelReady:
			if p.result == nil || (p.controller == nil && p.loadErr == nil) {
				return 0
			}
			win.KillTimer(hwnd, panelStartupTimer)
			if p.loadErr != nil {
				p.fail(p.loadErr)
			} else {
				if win.GetForegroundWindow() == hwnd {
					_ = p.controller.call(moveFocus, 0)
				}
				p.resolve(nil)
			}
			return 0
		case win.WM_TIMER:
			if wParam == panelStartupTimer && p.result != nil {
				p.fail(errors.New("WebView2 startup timed out"))
			} else if wParam == panelIdleTimer && !win.IsWindowVisible(hwnd) {
				win.DestroyWindow(hwnd)
			}
			return 0
		case wmPanelFit:
			p.fit(int32(wParam))
			return 0
		case wmPanelFailed:
			win.DestroyWindow(hwnd)
			return 0
		case win.WM_CLOSE:
			p.dismiss()
			return 0
		case win.WM_KEYDOWN:
			if wParam == win.VK_ESCAPE && !p.widget {
				p.dismiss()
				return 0
			}
		case win.WM_PAINT:
			if p.controller == nil {
				p.paintLoading()
				return 0
			}
		case win.WM_ACTIVATE:
			if !p.widget && uint16(wParam) == win.WA_INACTIVE && win.IsWindowVisible(hwnd) {
				win.PostMessage(hwnd, win.WM_CLOSE, 0, 0)
			}
		case win.WM_SETFOCUS:
			if p.controller != nil {
				_ = p.controller.call(moveFocus, 0)
			}
		case win.WM_SIZE:
			if p.controller != nil {
				_ = p.resizeWebView()
			}
		case win.WM_MOVE:
			if p.controller != nil {
				_ = p.controller.call(notifyParentMoved)
			}
		case win.WM_GETMINMAXINFO:
			if p.widget {
				info := *(**win.MINMAXINFO)(unsafe.Pointer(&lParam))
				info.PtMinTrackSize = widgetMinimum(win.GetDpiForWindow(hwnd))
				return 0
			}
		case win.WM_DPICHANGED:
			r := *(**win.RECT)(unsafe.Pointer(&lParam))
			win.SetWindowPos(hwnd, 0, r.Left, r.Top, r.Width(), r.Height(), win.SWP_NOACTIVATE|win.SWP_NOZORDER)
			return 0
		case win.WM_EXITSIZEMOVE:
			if p.widget {
				saveWidgetFrame(hwnd)
			}
		case win.WM_SETTINGCHANGE, win.WM_THEMECHANGED:
			p.applyAppearance()
		case win.WM_DESTROY:
			delete(panels, hwnd)
			p.hwnd = 0
			p.resolve(nil)
			if c := p.controller; c != nil {
				p.controller = nil
				_ = c.call(closeController)
				c.Release()
			}
		}
	}
	return win.DefWindowProc(hwnd, msg, wParam, lParam)
}
