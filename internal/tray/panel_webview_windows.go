package tray

import (
	"errors"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/tailscale/win"
	"github.com/wailsapp/go-webview2/pkg/combridge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

// Use the Go loader and COM bridge only. The high-level Chromium wrapper
// exits the process on initialization errors, which would also take down
// the tray when the runtime is missing.
func (p *panel) startWebView() error {
	dir, err := panelCacheDir()
	if err != nil {
		return err
	}
	return webviewloader.CreateCoreWebView2EnvironmentWithOptions(p,
		webviewloader.WithUserDataFolder(filepath.Join(dir, "WebView2")))
}

// WebView2.h vtable slots, including the inherited IUnknown methods.
// The generated pkg/webview2 callbacks include Go strings passed by
// value, which cannot be registered with windows.NewCallback on Win64.
const (
	// ICoreWebView2Environment10 and ICoreWebView2ControllerOptions
	createControllerOptions     = 20
	createControllerWithOptions = 21
	putInPrivate                = 6

	// ICoreWebView2Controller
	putVisible        = 4
	putBounds         = 6
	moveFocus         = 12
	notifyParentMoved = 23
	closeController   = 24
	getWebView        = 25

	// ICoreWebView2
	getSettings             = 3
	navigate                = 5
	addNavigationStarting   = 7
	addNavigationCompleted  = 15
	addProcessFailed        = 25
	addWebMessageReceived   = 34
	addNewWindowRequested   = 44
	addWindowCloseRequested = 59

	// ICoreWebView2Settings3
	putWebMessageEnabled             = 6
	putScriptDialogsEnabled          = 8
	putStatusBarEnabled              = 10
	putDevToolsEnabled               = 12
	putContextMenusEnabled           = 14
	putHostObjectsAllowed            = 16
	putBuiltInErrorPageEnabled       = 20
	putBrowserAcceleratorKeysEnabled = 24
)

type webObject struct{ combridge.IUnknownImpl }

//go:uintptrescapes
func (o *webObject) call(slot int, args ...uintptr) error {
	vtbl := *(**[60]uintptr)(unsafe.Pointer(o))
	hr, _, _ := syscall.SyscallN(vtbl[slot], append([]uintptr{uintptr(unsafe.Pointer(o))}, args...)...)
	if int32(hr) < 0 {
		return syscall.Errno(uint32(hr))
	}
	return nil
}

func (o *webObject) get(slot int) (*webObject, error) {
	var out *webObject
	err := o.call(slot, uintptr(unsafe.Pointer(&out)))
	return out, err
}

func queryWebInterface(o *combridge.IUnknownImpl, guid string) (*webObject, error) {
	iid, err := windows.GUIDFromString(guid)
	if err != nil {
		return nil, err
	}
	var out *combridge.IUnknownImpl
	err = o.QueryInterface(&iid, &out)
	return (*webObject)(unsafe.Pointer(out)), err
}

// COM owns callbacks until the operation finishes or the controller
// closes. The bridge keeps the Go handlers alive and manages IUnknown.
type controllerReady func(int32, *webObject)
type navigationStarting func(*webObject)
type navigationCompleted func(*webObject)
type newWindowRequested func(*webObject)
type windowCloseRequested func(*webObject)
type processFailed func(*webObject)
type webMessageReceived func(*webObject)

func init() {
	combridge.RegisterVTable[combridge.IUnknown, controllerReady]("{6C4819F3-C9B7-4260-8127-C9F5BDE7F68C}",
		func(this uintptr, hr int32, c *webObject) uintptr {
			combridge.Resolve[controllerReady](this)(hr, c)
			return 0
		})
	registerWebEvent[navigationStarting]("{9ADBE429-F36D-432B-9DDC-F8881FBD76E3}")
	registerWebEvent[navigationCompleted]("{D33A35BF-1C49-4F98-93AB-006E0533FE1C}")
	registerWebEvent[newWindowRequested]("{D4C185FE-C81C-4989-97AF-2D3FA7AB5651}")
	registerWebEvent[processFailed]("{79E0AEA4-990B-42D9-AA1D-0FCC2E5BC7F1}")
	registerWebEvent[webMessageReceived]("{57213F19-00E6-49FA-8E07-898EA01ECBD2}")
	registerWebEvent[windowCloseRequested]("{5C19E9E0-092F-486B-AFFA-CA8231913039}")
}

func registerWebEvent[T ~func(*webObject)](iid string) {
	combridge.RegisterVTable[combridge.IUnknown, T](iid,
		func(this, sender uintptr, args *webObject) uintptr {
			combridge.Resolve[T](this)(args)
			return 0
		})
}

func subscribe[T ~func(*webObject)](view *webObject, add int, handler T) error {
	callback := combridge.New(handler)
	defer callback.Close()
	var token int64
	return view.call(add, callback.Ref(), uintptr(unsafe.Pointer(&token)))
}

func (p *panel) EnvironmentCompleted(hr webviewloader.HRESULT, env *webviewloader.ICoreWebView2Environment) webviewloader.HRESULT {
	if p.hwnd == 0 {
		return 0
	}
	if hr < 0 || env == nil {
		p.loaded(errors.New("WebView2 environment unavailable"))
	} else if err := p.createController(env); err != nil {
		p.loaded(err)
	}
	return 0
}

func (p *panel) createController(env *webviewloader.ICoreWebView2Environment) error {
	// Request an InPrivate controller before sending the URL that the
	// local server exchanges for an HttpOnly cookie.
	env10, err := queryWebInterface(env, "{EE0EB9DF-6F12-46CE-B53F-3F47B9C928E0}")
	if err != nil {
		return err
	}
	defer env10.Release()
	opts, err := env10.get(createControllerOptions)
	if err != nil {
		return err
	}
	defer opts.Release()
	if err := opts.call(putInPrivate, 1); err != nil {
		return err
	}
	handler := combridge.New[controllerReady](p.controllerCreated)
	defer handler.Close()
	return env10.call(createControllerWithOptions, uintptr(p.hwnd), uintptr(unsafe.Pointer(opts)), handler.Ref())
}

func (p *panel) controllerCreated(hr int32, c *webObject) {
	if p.hwnd == 0 {
		if c != nil {
			_ = c.call(closeController)
		}
		return
	}
	if hr < 0 || c == nil {
		p.loaded(errors.New("WebView2 controller unavailable"))
		return
	}
	c.AddRef()
	p.controller = c
	if err := p.navigate(); err != nil {
		p.loaded(err)
	}
}

func (p *panel) resizeWebView() error {
	var r win.RECT
	if !win.GetClientRect(p.hwnd, &r) {
		return errors.New("no panel client area")
	}
	if runtime.GOARCH == "arm64" {
		// ARM64 passes the 16-byte RECT in two registers, x64 by address.
		words := *(*[2]uintptr)(unsafe.Pointer(&r))
		return p.controller.call(putBounds, words[0], words[1])
	}
	return p.controller.call(putBounds, uintptr(unsafe.Pointer(&r)))
}

func (p *panel) navigate() error {
	view, err := p.controller.get(getWebView)
	if err != nil {
		return err
	}
	defer view.Release()
	if err := configureWebView(view, !p.widget); err != nil {
		return err
	}
	if err := subscribe[navigationStarting](view, addNavigationStarting, p.navigationStarting); err != nil {
		return err
	}
	if err := subscribe[navigationCompleted](view, addNavigationCompleted, p.navigationCompleted); err != nil {
		return err
	}
	if err := subscribe[newWindowRequested](view, addNewWindowRequested, func(a *webObject) {
		const putHandled = 6
		_ = a.call(putHandled, 1)
	}); err != nil {
		return err
	}
	if err := subscribe[windowCloseRequested](view, addWindowCloseRequested, func(_ *webObject) {
		if p.hwnd != 0 {
			win.PostMessage(p.hwnd, win.WM_CLOSE, 0, 0)
		}
	}); err != nil {
		return err
	}
	if err := subscribe[processFailed](view, addProcessFailed, p.processFailed); err != nil {
		return err
	}
	if !p.widget {
		if err := subscribe[webMessageReceived](view, addWebMessageReceived, p.messageReceived); err != nil {
			return err
		}
	}
	if err := p.resizeWebView(); err != nil {
		return err
	}
	// The controller must be visible for WebView2 to paint the page,
	// even if it initialized before the host was shown.
	if err := p.controller.call(putVisible, 1); err != nil {
		return err
	}
	url, err := windows.UTF16PtrFromString(p.target)
	if err != nil {
		return err
	}
	return view.call(navigate, uintptr(unsafe.Pointer(url)))
}

// Only Quick view may post messages, and only its height is read from them.
func configureWebView(view *webObject, messages bool) error {
	settings, err := view.get(getSettings)
	if err != nil {
		return err
	}
	defer settings.Release()
	settings3, err := queryWebInterface(&settings.IUnknownImpl, "{FDB5AB74-AF33-4854-84F0-0A631DEB5EBA}")
	if err != nil {
		return err
	}
	defer settings3.Release()
	for _, setting := range []int{putStatusBarEnabled, putContextMenusEnabled, putDevToolsEnabled,
		putScriptDialogsEnabled, putHostObjectsAllowed, putWebMessageEnabled, putBuiltInErrorPageEnabled,
		putBrowserAcceleratorKeysEnabled} {
		if err := settings3.call(setting, 0); err != nil {
			return err
		}
	}
	if messages {
		return settings3.call(putWebMessageEnabled, 1)
	}
	return nil
}

// Allow the local server's redirect to the same path without the token.
// Other documents, including dropped files and other ports, are blocked.
func (p *panel) navigationStarting(a *webObject) {
	const getURI, putCancel = 3, 8
	var uri *uint16
	err := a.call(getURI, uintptr(unsafe.Pointer(&uri)))
	if uri != nil {
		defer windows.CoTaskMemFree(unsafe.Pointer(uri))
	}
	if err != nil || uri == nil || !p.allowsNavigation(windows.UTF16PtrToString(uri)) {
		_ = a.call(putCancel, 1)
	}
}

func (p *panel) allowsNavigation(target string) bool {
	clean, _, _ := strings.Cut(p.target, "?")
	return target == p.target || target == clean
}

func (p *panel) navigationCompleted(a *webObject) {
	const getIsSuccess = 3
	var ok int32
	if err := a.call(getIsSuccess, uintptr(unsafe.Pointer(&ok))); err != nil || ok == 0 {
		p.loaded(errors.New("WebView2 could not load panel"))
		return
	}
	p.loaded(nil)
}

// Resize outside the callback, as for the other window changes.
func (p *panel) messageReceived(a *webObject) {
	const getWebMessageAsJSON = 4
	var text *uint16
	err := a.call(getWebMessageAsJSON, uintptr(unsafe.Pointer(&text)))
	if text != nil {
		defer windows.CoTaskMemFree(unsafe.Pointer(text))
	}
	if err != nil || text == nil || p.hwnd == 0 {
		return
	}
	if height, err := strconv.ParseInt(windows.UTF16PtrToString(text), 10, 32); err == nil && height > 0 {
		win.PostMessage(p.hwnd, wmPanelFit, uintptr(height), 0)
	}
}

func (p *panel) processFailed(a *webObject) {
	const getProcessFailedKind, browserExited, rendererExited = 3, 0, 1
	var kind int32
	if err := a.call(getProcessFailedKind, uintptr(unsafe.Pointer(&kind))); err != nil || p.hwnd == 0 {
		return
	}
	switch kind {
	case browserExited, rendererExited:
		if p.result != nil {
			p.loaded(errors.New("WebView2 exited during panel startup"))
		} else {
			win.PostMessage(p.hwnd, wmPanelFailed, 0, 0)
		}
	}
}
