//go:build windows

// Package winsys reads idle time and session/power notifications on Windows. Standard user, no admin:
// GetLastInputInfo and the session/power window messages need no privilege. Only idle seconds are read, never
// keys, apps or window titles (SPEC 13).
package winsys

import (
	"errors"
	"syscall"
	"unsafe"
)

var (
	user32         = syscall.NewLazyDLL("user32.dll")
	kernel32       = syscall.NewLazyDLL("kernel32.dll")
	pGetLastInput  = user32.NewProc("GetLastInputInfo")
	pOpenInputDesk = user32.NewProc("OpenInputDesktop")
	pCloseDesktop  = user32.NewProc("CloseDesktop")
	pGetTickCount  = kernel32.NewProc("GetTickCount")
)

type lastInputInfo struct {
	cbSize uint32
	dwTime uint32
}

const desktopSwitchDesktop = 0x0100

// Reader implements presence.IdleReader.
type Reader struct{}

func (Reader) Read() (float64, bool, error) {
	li := lastInputInfo{cbSize: uint32(unsafe.Sizeof(lastInputInfo{}))}
	r, _, e := pGetLastInput.Call(uintptr(unsafe.Pointer(&li)))
	if r == 0 {
		return 0, false, errors.New("GetLastInputInfo failed: " + e.Error())
	}
	tick, _, _ := pGetTickCount.Call()
	idleMs := uint32(tick) - li.dwTime // wraps correctly across the 49.7 day tick rollover
	return float64(idleMs) / 1000.0, inputDesktopAvailable(), nil
}

// inputDesktopAvailable is false while the lock screen or another session's secure desktop has the input.
func inputDesktopAvailable() bool {
	h, _, _ := pOpenInputDesk.Call(0, 0, desktopSwitchDesktop)
	if h == 0 {
		return false
	}
	pCloseDesktop.Call(h)
	return true
}
