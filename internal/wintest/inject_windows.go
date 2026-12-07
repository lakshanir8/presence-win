//go:build windows

// Package wintest has helpers that only tests use: they make real input and real window messages on the CI runner.
package wintest

import (
	"syscall"
	"unsafe"
)

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	pSendInput    = user32.NewProc("SendInput")
	pFindWindow   = user32.NewProc("FindWindowW")
	pSendMessage  = user32.NewProc("SendMessageW")
	pSetCursorPos = user32.NewProc("SetCursorPos")
	pGetCursorPos = user32.NewProc("GetCursorPos")
	pKeybd        = user32.NewProc("keybd_event")
)

type mouseInput struct {
	typ       uint32
	_         uint32
	dx, dy    int32
	mouseData uint32
	flags     uint32
	time      uint32
	extra     uintptr
}

// Input injects one mouse move of a pixel and back plus an F15 key press, which is real input to the system: the
// same thing GetLastInputInfo counts. F15 does nothing in any app.
func Input() {
	type pt struct{ x, y int32 }
	var p pt
	pGetCursorPos.Call(uintptr(unsafe.Pointer(&p)))
	in := mouseInput{typ: 0, dx: 1, dy: 0, flags: 0x0001} // INPUT_MOUSE, MOUSEEVENTF_MOVE (relative)
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	in.dx = -1
	pSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	pKeybd.Call(0x7E, 0, 0, 0)
	pKeybd.Call(0x7E, 0, 2, 0) // KEYEVENTF_KEYUP
}

// Window finds the hidden presence window by its class name.
func Window(class string) uintptr {
	n, _ := syscall.UTF16PtrFromString(class)
	h, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(n)), 0)
	return h
}

// Send delivers a window message synchronously.
func Send(h uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	r, _, _ := pSendMessage.Call(h, uintptr(msg), wParam, lParam)
	return r
}
