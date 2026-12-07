//go:build windows

package winsys

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/lakshanir8/presence-win/internal/presence"
)

var (
	wtsapi32          = syscall.NewLazyDLL("wtsapi32.dll")
	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pPostMessage      = user32.NewProc("PostMessageW")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pPostQuit         = user32.NewProc("PostQuitMessage")
	pWTSRegister      = wtsapi32.NewProc("WTSRegisterSessionNotification")
	pWTSUnregister    = wtsapi32.NewProc("WTSUnRegisterSessionNotification")
	pGetModuleHandle  = kernel32.NewProc("GetModuleHandleW")
)

const (
	wmClose            = 0x0010
	wmQueryEndSession  = 0x0011
	wmEndSession       = 0x0016
	wmPowerBroadcast   = 0x0218
	wmWTSSessionChange = 0x02B1

	pbtAPMSuspend         = 0x0004
	pbtAPMResumeAutomatic = 0x0012

	wtsConsoleConnect    = 1
	wtsConsoleDisconnect = 2
	wtsRemoteConnect     = 3
	wtsRemoteDisconnect  = 4
	wtsSessionLogon      = 5
	wtsSessionLogoff     = 6
	wtsSessionLock       = 7
	wtsSessionUnlock     = 8
)

type wndClassEx struct {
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

type point struct{ x, y int32 }
type msg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

// SessionSource maps session and power notifications to presence events:
//
//	WTS_SESSION_LOCK/UNLOCK -> lock/unlock; console/remote disconnect -> sessionResigned, connect -> sessionActive;
//	PBT_APMSUSPEND/RESUMEAUTOMATIC -> sleep/wake; WM_ENDSESSION -> powerOff (logoff, restart, shutdown).
//
// It uses a hidden top-level window (never shown) because broadcast power messages do not reach message-only windows.
type SessionSource struct {
	mu      sync.Mutex
	hwnd    uintptr
	done    chan struct{}
	deliver func(presence.Event)
	// OnEndSession runs synchronously inside WM_ENDSESSION, after powerOff is delivered, so the caller can flush
	// and save before Windows ends the process (the Mac's applicationWillTerminate).
	OnEndSession func()
}

var active *SessionSource // wndProc is a package-level callback; one source per process

func (s *SessionSource) Start(deliver func(presence.Event)) {
	s.deliver = deliver
	active = s
	ready := make(chan struct{})
	s.done = make(chan struct{})
	go s.loop(ready)
	<-ready
}

func (s *SessionSource) Stop() {
	s.mu.Lock()
	h := s.hwnd
	s.mu.Unlock()
	if h != 0 {
		pPostMessage.Call(h, wmClose, 0, 0)
		<-s.done
	}
}

func wndProc(hwnd, m, wParam, lParam uintptr) uintptr {
	s := active
	if s != nil && s.deliver != nil {
		switch uint32(m) {
		case wmWTSSessionChange:
			switch wParam {
			case wtsSessionLock:
				s.deliver(presence.Simple(presence.KindLock))
			case wtsSessionUnlock:
				s.deliver(presence.Simple(presence.KindUnlock))
			case wtsConsoleDisconnect, wtsRemoteDisconnect:
				s.deliver(presence.Simple(presence.KindSessionResigned))
			case wtsConsoleConnect, wtsRemoteConnect:
				s.deliver(presence.Simple(presence.KindSessionActive))
			}
		case wmPowerBroadcast:
			switch wParam {
			case pbtAPMSuspend:
				s.deliver(presence.Simple(presence.KindSleep))
			case pbtAPMResumeAutomatic:
				s.deliver(presence.Simple(presence.KindWake))
			}
		case wmEndSession:
			if wParam != 0 {
				s.deliver(presence.Simple(presence.KindPowerOff))
				if s.OnEndSession != nil {
					s.OnEndSession()
				}
			}
		case wmClose:
			pWTSUnregister.Call(hwnd)
			pDestroyWindow.Call(hwnd)
			return 0
		}
	}
	if uint32(m) == 0x0002 { // WM_DESTROY
		pPostQuit.Call(0)
		return 0
	}
	r, _, _ := pDefWindowProc.Call(hwnd, m, wParam, lParam)
	return r
}

func (s *SessionSource) loop(ready chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(s.done)
	hinst, _, _ := pGetModuleHandle.Call(0)
	name, _ := syscall.UTF16PtrFromString("CadencePresenceSink")
	wc := wndClassEx{lpfnWndProc: syscall.NewCallback(wndProc), hInstance: hinst, lpszClassName: name}
	wc.cbSize = uint32(unsafe.Sizeof(wc))
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	h, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)), 0, 0, 0, 0, 0, 0, 0, hinst, 0)
	if h != 0 {
		pWTSRegister.Call(h, 0) // NOTIFY_FOR_THIS_SESSION
	}
	s.mu.Lock()
	s.hwnd = h
	s.mu.Unlock()
	close(ready)
	if h == 0 {
		return
	}
	var m msg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
