//go:build windows

package tray

import (
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	shell32  = windows.NewLazySystemDLL("shell32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")

	procRegisterClassExW          = user32.NewProc("RegisterClassExW")
	procUnregisterClassW          = user32.NewProc("UnregisterClassW")
	procCreateWindowExW           = user32.NewProc("CreateWindowExW")
	procDestroyWindow             = user32.NewProc("DestroyWindow")
	procDefWindowProcW            = user32.NewProc("DefWindowProcW")
	procGetMessageW               = user32.NewProc("GetMessageW")
	procTranslateMessage          = user32.NewProc("TranslateMessage")
	procDispatchMessageW          = user32.NewProc("DispatchMessageW")
	procPostMessageW              = user32.NewProc("PostMessageW")
	procPostQuitMessage           = user32.NewProc("PostQuitMessage")
	procRegisterWindowMessageW    = user32.NewProc("RegisterWindowMessageW")
	procCreatePopupMenu           = user32.NewProc("CreatePopupMenu")
	procDestroyMenu               = user32.NewProc("DestroyMenu")
	procAppendMenuW               = user32.NewProc("AppendMenuW")
	procTrackPopupMenuEx          = user32.NewProc("TrackPopupMenuEx")
	procGetCursorPos              = user32.NewProc("GetCursorPos")
	procSetForegroundWindow       = user32.NewProc("SetForegroundWindow")
	procCreateIconFromResourceEx  = user32.NewProc("CreateIconFromResourceEx")
	procDestroyIcon               = user32.NewProc("DestroyIcon")
	procLoadIconW                 = user32.NewProc("LoadIconW")
	procGetSystemMetrics          = user32.NewProc("GetSystemMetrics")
	procShellNotifyIconW          = shell32.NewProc("Shell_NotifyIconW")
	procGetModuleHandleW          = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmNull           = 0x0000
	wmDestroy        = 0x0002
	wmClose          = 0x0010
	wmContextMenu    = 0x007B
	wmLButtonUp      = 0x0202
	wmRButtonUp      = 0x0205
	wmUser           = 0x0400
	wmTrayCallback   = wmUser + 1

	nimAdd    = 0x00000000
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004

	tpmRightButton = 0x0002
	tpmNoNotify    = 0x0080
	tpmReturnCmd   = 0x0100

	smCxSmIcon     = 49
	smCySmIcon     = 50
	idiApplication = 32512
)

type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         guid
	hBalloonIcon     uintptr
}

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	X int32
	Y int32
}

type winMsg struct {
	hWnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type windowsTray struct {
	opts              Options
	hwnd              uintptr
	hIcon             uintptr
	iconOwned         bool
	hInstance         uintptr
	className         *uint16
	taskbarCreatedMsg uint32
	stopOnce          sync.Once
	done              chan struct{}
}

var (
	activeTraysMu sync.RWMutex
	activeTrays   = make(map[uintptr]*windowsTray)
	wndProcOnce   sync.Once
	wndProcPtr    uintptr
)

func getWndProc() uintptr {
	wndProcOnce.Do(func() {
		wndProcPtr = syscall.NewCallback(trayWndProc)
	})
	return wndProcPtr
}

func trayWndProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	activeTraysMu.RLock()
	t := activeTrays[hwnd]
	activeTraysMu.RUnlock()

	if t != nil {
		if t.taskbarCreatedMsg != 0 && msg == t.taskbarCreatedMsg {
			t.addIcon()
			return 0
		}
		switch msg {
		case wmTrayCallback:
			switch uint32(lParam) {
			case wmLButtonUp:
				if t.opts.OnShow != nil {
					go t.opts.OnShow()
				}
			case wmRButtonUp, wmContextMenu:
				t.showContextMenu()
			}
			return 0
		case wmClose:
			procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			t.removeIcon()
			procPostQuitMessage.Call(0)
			return 0
		}
	}

	ret, _, _ := procDefWindowProcW.Call(hwnd, uintptr(msg), wParam, lParam)
	return ret
}

// Start launches the native Windows system tray icon on a dedicated OS thread.
func Start(opts Options) (Controller, error) {
	if opts.Tooltip == "" {
		opts.Tooltip = "CS2 个人配置备份工具"
	}

	t := &windowsTray{
		opts: opts,
		done: make(chan struct{}),
	}

	ready := make(chan error, 1)
	go t.runLoop(ready)

	if err := <-ready; err != nil {
		return nil, err
	}
	return t, nil
}

func (t *windowsTray) runLoop(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(t.done)

	hInstance, _, _ := procGetModuleHandleW.Call(0)
	t.hInstance = hInstance

	classNameStr := fmt.Sprintf("CS2BackupTrayClass_%d", windows.GetCurrentThreadId())
	className, err := windows.UTF16PtrFromString(classNameStr)
	if err != nil {
		ready <- err
		return
	}
	t.className = className

	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   getWndProc(),
		hInstance:     hInstance,
		lpszClassName: className,
	}
	atom, _, regErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if atom == 0 {
		ready <- fmt.Errorf("RegisterClassExW failed: %w", regErr)
		return
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), hInstance)

	windowTitle, _ := windows.UTF16PtrFromString("CS2BackupTrayWindow")
	hwnd, _, createErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(windowTitle)),
		0,
		0, 0, 0, 0,
		0, 0,
		hInstance,
		0,
	)
	if hwnd == 0 {
		ready <- fmt.Errorf("CreateWindowExW failed: %w", createErr)
		return
	}
	t.hwnd = hwnd

	taskbarMsgName, _ := windows.UTF16PtrFromString("TaskbarCreated")
	tbMsg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(taskbarMsgName)))
	t.taskbarCreatedMsg = uint32(tbMsg)

	t.hIcon, t.iconOwned = loadTrayIcon(t.opts.IconBytes)
	defer func() {
		if t.iconOwned && t.hIcon != 0 {
			procDestroyIcon.Call(t.hIcon)
			t.hIcon = 0
		}
	}()

	activeTraysMu.Lock()
	activeTrays[hwnd] = t
	activeTraysMu.Unlock()
	defer func() {
		activeTraysMu.Lock()
		delete(activeTrays, hwnd)
		activeTraysMu.Unlock()
	}()

	if !t.addIcon() {
		procDestroyWindow.Call(hwnd)
		ready <- fmt.Errorf("Shell_NotifyIconW(NIM_ADD) failed")
		return
	}

	ready <- nil

	var m winMsg
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func (t *windowsTray) addIcon() bool {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = t.hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = t.hIcon

	tipUTF16, err := windows.UTF16FromString(t.opts.Tooltip)
	if err == nil {
		copy(nid.szTip[:len(nid.szTip)-1], tipUTF16)
	}

	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	return r != 0
}

func (t *windowsTray) removeIcon() {
	if t.hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = t.hwnd
	nid.uID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func populatePopupMenu(hMenu uintptr, items []MenuItem, dispatch *menuDispatchTable, parentDisabled bool) {
	for _, item := range items {
		if item.Separator {
			procAppendMenuW.Call(hMenu, mfSeparator, 0, 0)
			continue
		}

		effective := item
		if parentDisabled {
			effective.Disabled = true
		}

		labelPtr, err := windows.UTF16PtrFromString(escapeWin32MenuLabel(effective.Label))
		if err != nil {
			continue
		}

		flags := menuItemFlags(effective)
		if len(effective.SubMenu) > 0 {
			hSub, _, _ := procCreatePopupMenu.Call()
			if hSub == 0 {
				continue
			}
			populatePopupMenu(hSub, effective.SubMenu, dispatch, effective.Disabled)
			r, _, _ := procAppendMenuW.Call(hMenu, flags, hSub, uintptr(unsafe.Pointer(labelPtr)))
			if r == 0 {
				// Failed to attach submenu to parent; destroy immediately to avoid HMENU leak.
				procDestroyMenu.Call(hSub)
			}
			continue
		}

		cmdID := dispatch.register(effective)
		procAppendMenuW.Call(hMenu, flags, cmdID, uintptr(unsafe.Pointer(labelPtr)))
	}
}

func (t *windowsTray) showContextMenu() {
	hMenu, _, _ := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return
	}
	// DestroyMenu recursively destroys all attached popup submenus.
	defer procDestroyMenu.Call(hMenu)

	items := resolveMenuItems(t.opts)
	dispatch := newMenuDispatchTable()
	populatePopupMenu(hMenu, items, dispatch, false)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(t.hwnd)

	cmd, _, _ := procTrackPopupMenuEx.Call(
		hMenu,
		tpmRightButton|tpmReturnCmd|tpmNoNotify,
		uintptr(pt.X),
		uintptr(pt.Y),
		t.hwnd,
		0,
	)
	procPostMessageW.Call(t.hwnd, wmNull, 0, 0)

	if fn := dispatch.lookup(cmd); fn != nil {
		go fn()
	}
}

// buildPopupMenuForTest builds a real Win32 HMENU tree (including nested submenus)
// and immediately destroys it, verifying recursive popup construction and cleanup
// without displaying any UI.
func buildPopupMenuForTest(items []MenuItem) (*menuDispatchTable, error) {
	hMenu, _, err := procCreatePopupMenu.Call()
	if hMenu == 0 {
		return nil, fmt.Errorf("CreatePopupMenu failed: %w", err)
	}
	defer procDestroyMenu.Call(hMenu)

	dispatch := newMenuDispatchTable()
	populatePopupMenu(hMenu, items, dispatch, false)
	return dispatch, nil
}

// Stop removes the tray icon and cleanly shuts down its Win32 message loop.
func (t *windowsTray) Stop() {
	t.stopOnce.Do(func() {
		if t.hwnd != 0 {
			procPostMessageW.Call(t.hwnd, wmClose, 0, 0)
		}
		<-t.done
	})
}

func loadTrayIcon(icoBytes []byte) (uintptr, bool) {
	cx, _, _ := procGetSystemMetrics.Call(smCxSmIcon)
	cy, _, _ := procGetSystemMetrics.Call(smCySmIcon)
	if cx == 0 {
		cx = 16
	}
	if cy == 0 {
		cy = 16
	}

	if payload := extractBestICOEntry(icoBytes, int(cx)); len(payload) > 0 {
		hIcon, _, _ := procCreateIconFromResourceEx.Call(
			uintptr(unsafe.Pointer(&payload[0])),
			uintptr(len(payload)),
			1,          // fIcon = TRUE
			0x00030000, // dwVer
			cx,
			cy,
			0,
		)
		if hIcon != 0 {
			return hIcon, true
		}
	}

	// Fallback to standard application icon if embedded ICO is unavailable.
	hIcon, _, _ := procLoadIconW.Call(0, uintptr(idiApplication))
	return hIcon, false
}
