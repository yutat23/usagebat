package tray

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32Panel   = windows.NewLazySystemDLL("user32.dll")
	textPanel     = user32Panel.NewProc("GetWindowTextW")
	positionPanel = user32Panel.NewProc("SetWindowPos")
	frontPanel    = user32Panel.NewProc("SetForegroundWindow")
	panelLock     sync.Mutex
	panelNames    [2]string
)

type searchPanel struct {
	title  string
	handle uintptr
}

var findPanel = windows.NewCallback(func(hwnd uintptr, param unsafe.Pointer) uintptr {
	search := (*searchPanel)(param)
	var buf [256]uint16
	textPanel.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if strings.HasPrefix(windows.UTF16ToString(buf[:]), search.title) {
		search.handle = hwnd
		return 0
	}
	return 1
})

func panelHandle(name string) uintptr {
	if name == "" {
		return 0
	}
	q := searchPanel{title: name}
	_ = windows.EnumWindows(findPanel, unsafe.Pointer(&q))
	return q.handle
}

// Edge app windows keep the existing pure Go Windows builds. Only the
// uniquely named widget is pinned, never a user's normal browser window.
func OpenPanel(url string, widget bool) error {
	panelLock.Lock()
	defer panelLock.Unlock()
	idx, size := 0, "440,675"
	if widget {
		idx, size = 1, "390,450"
	}
	if hwnd := panelHandle(panelNames[idx]); hwnd != 0 {
		user32Panel.NewProc("ShowWindow").Call(hwnd, 9)
		frontPanel.Call(hwnd)
		return nil
	}
	var nonce [8]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return err
	}
	name := "usagebat " + hex.EncodeToString(nonce[:])
	for _, env := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
		dir := os.Getenv(env)
		if !filepath.IsAbs(dir) {
			continue
		}
		edge := filepath.Join(dir, "Microsoft", "Edge", "Application", "msedge.exe")
		if _, err := os.Stat(edge); err != nil {
			continue
		}
		cmd := exec.Command(edge, "--app="+url+"#"+hex.EncodeToString(nonce[:]), "--window-size="+size)
		if err := cmd.Start(); err != nil {
			continue
		}
		go cmd.Wait()
		panelNames[idx] = name
		if widget {
			go func() {
				for i := 0; i < 60; i++ {
					time.Sleep(200 * time.Millisecond)
					if hwnd := panelHandle(name); hwnd != 0 {
						// HWND_TOPMOST, SWP_NOSIZE | SWP_NOMOVE | SWP_NOACTIVATE.
						positionPanel.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x13)
						return
					}
				}
			}()
		}
		return nil
	}
	return errors.New("Edge app mode unavailable")
}
