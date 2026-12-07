//go:build windows

package winsys

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	pCreateMutex  = kernel32.NewProc("CreateMutexW")
	pCreateEvent  = kernel32.NewProc("CreateEventW")
	pOpenEvent    = kernel32.NewProc("OpenEventW")
	pSetEvent     = kernel32.NewProc("SetEvent")
	pWaitObject   = kernel32.NewProc("WaitForSingleObject")
	pCloseHandle  = kernel32.NewProc("CloseHandle")
	pAttachConsol = kernel32.NewProc("AttachConsole")
	pGetStdHandle = kernel32.NewProc("GetStdHandle")
)

const (
	errorAlreadyExists = 183
	eventModifyState   = 0x0002
	waitObject0        = 0
)

func sysExe(name string) string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", name)
}

func run(timeout time.Duration, exe string, args ...string) ([]byte, []byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return out.Bytes(), errb.Bytes(), fmt.Errorf("%s took longer than %s", filepath.Base(exe), timeout)
	}
	return out.Bytes(), errb.Bytes(), err
}

// CurrentUserSID returns the SID string of the user running this process.
func CurrentUserSID() (string, error) {
	out, _, err := run(20*time.Second, sysExe("whoami.exe"), "/user", "/fo", "csv", "/nh")
	if err != nil {
		return "", err
	}
	rec, err := csv.NewReader(bytes.NewReader(out)).Read()
	if err != nil || len(rec) < 2 || !strings.HasPrefix(rec[1], "S-1-") {
		return "", errors.New("cannot read the user SID")
	}
	return rec[1], nil
}

// RestrictToCurrentUser is the Windows form of folder 0700 / files 0600 (SPEC 7.4): inheritance off, full control for
// this user only. It needs no admin: a user always owns what they create in their own profile.
func RestrictToCurrentUser(dir string) error {
	sid, err := CurrentUserSID()
	if err != nil {
		return err
	}
	// Three steps, each its own call: drop inherited entries, grant the owner, then remove any explicit entry left
	// for SYSTEM or Administrators (the Mac's 0700 and 0600 mean the owner only).
	steps := [][]string{
		{dir, "/inheritance:r"},
		{dir, "/grant:r", "*" + sid + ":(OI)(CI)F"},
		{dir, "/remove:g", "*S-1-5-18", "*S-1-5-32-544"},
	}
	for i, a := range steps {
		_, errb, err := run(30*time.Second, sysExe("icacls.exe"), a...)
		if err != nil && i < 2 {
			return fmt.Errorf("icacls: %v: %s", err, strings.TrimSpace(string(errb)))
		}
	}
	return nil
}

// ACLEntries lists the "principal:rights" entries on a path, for tests and `doctor`.
func ACLEntries(path string) ([]string, error) {
	out, _, err := run(30*time.Second, sysExe("icacls.exe"), path)
	if err != nil {
		return nil, err
	}
	var entries []string
	for _, l := range strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "Successfully") {
			continue
		}
		l = strings.TrimPrefix(l, path)
		if strings.Contains(l, ":(") {
			entries = append(entries, strings.TrimSpace(l))
		}
	}
	return entries, nil
}

// SingleInstance takes a per-session mutex. It returns false when another copy already runs, so two processes never
// write the same spool. The handle is held until the process exits.
func SingleInstance(name string) (bool, error) {
	n, _ := syscall.UTF16PtrFromString(`Local\` + name)
	h, _, e := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return false, e
	}
	if errno, ok := e.(syscall.Errno); ok && errno == errorAlreadyExists {
		return false, nil
	}
	return true, nil
}

// StopEvent is the named event `stop` signals to end the running process cleanly.
type StopEvent struct{ h uintptr }

const stopEventName = `Local\CadencePresenceStop`

func CreateStopEvent() (*StopEvent, error) {
	n, _ := syscall.UTF16PtrFromString(stopEventName)
	h, _, e := pCreateEvent.Call(0, 1, 0, uintptr(unsafe.Pointer(n))) // manual reset, unsignalled
	if h == 0 {
		return nil, e
	}
	return &StopEvent{h}, nil
}

// Wait blocks up to d and reports whether the event was signalled.
func (s *StopEvent) Wait(d time.Duration) bool {
	r, _, _ := pWaitObject.Call(s.h, uintptr(d.Milliseconds()))
	return r == waitObject0
}

// SignalStop sets the event of a running process. It reports false when none is running.
func SignalStop() bool {
	n, _ := syscall.UTF16PtrFromString(stopEventName)
	h, _, _ := pOpenEvent.Call(eventModifyState, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return false
	}
	pSetEvent.Call(h)
	pCloseHandle.Call(h)
	return true
}

// IsRunning reports whether a copy of the tool holds the stop event.
func IsRunning() bool {
	n, _ := syscall.UTF16PtrFromString(stopEventName)
	h, _, _ := pOpenEvent.Call(eventModifyState, 0, uintptr(unsafe.Pointer(n)))
	if h == 0 {
		return false
	}
	pCloseHandle.Call(h)
	return true
}

var pGetDynTZ = kernel32.NewProc("GetDynamicTimeZoneInformation")

type dynamicTZ struct {
	Bias            int32
	StandardName    [32]uint16
	StandardDate    [8]uint16
	StandardBias    int32
	DaylightName    [32]uint16
	DaylightDate    [8]uint16
	DaylightBias    int32
	TimeZoneKeyName [128]uint16
	DynamicDST      uint8
}

// TimeZoneKey is the Windows time zone key of the machine right now (for example "India Standard Time"). Go reads the
// zone once at start, so the tool restarts itself when this changes.
func TimeZoneKey() string {
	var d dynamicTZ
	if r, _, _ := pGetDynTZ.Call(uintptr(unsafe.Pointer(&d))); r == 0xFFFFFFFF {
		return ""
	}
	return syscall.UTF16ToString(d.TimeZoneKeyName[:])
}

const runKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`
const runValue = "CadencePresence"

// InstallAutostart starts the tool at sign-in through the per-user Run key. No admin, nothing outside HKCU.
func InstallAutostart(exe string, args ...string) error {
	cmdline := `"` + exe + `"`
	if len(args) > 0 {
		cmdline += " " + strings.Join(args, " ")
	}
	_, errb, err := run(20*time.Second, sysExe("reg.exe"), "add", runKey, "/v", runValue, "/t", "REG_SZ", "/d", cmdline, "/f")
	if err != nil {
		return fmt.Errorf("reg add: %v: %s", err, strings.TrimSpace(string(errb)))
	}
	return nil
}

func UninstallAutostart() error {
	_, errb, err := run(20*time.Second, sysExe("reg.exe"), "delete", runKey, "/v", runValue, "/f")
	if err != nil && !strings.Contains(string(errb), "unable to find") {
		return fmt.Errorf("reg delete: %v: %s", err, strings.TrimSpace(string(errb)))
	}
	return nil
}

// Autostart returns the command line registered at sign-in, or "" when not installed.
func Autostart() string {
	out, _, err := run(20*time.Second, sysExe("reg.exe"), "query", runKey, "/v", runValue)
	if err != nil {
		return ""
	}
	for _, l := range strings.Split(strings.ReplaceAll(string(out), "\r", ""), "\n") {
		f := strings.SplitN(strings.TrimSpace(l), "REG_SZ", 2)
		if len(f) == 2 && strings.TrimSpace(f[0]) == runValue {
			return strings.TrimSpace(f[1])
		}
	}
	return ""
}

// AttachParentConsole lets a windowsgui build print to the terminal it was started from.
func AttachParentConsole() {
	// Output already redirected to a pipe or file: leave it alone.
	if h, _, _ := pGetStdHandle.Call(^uintptr(10)); h != 0 && h != ^uintptr(0) {
		return
	}
	if r, _, _ := pAttachConsol.Call(^uintptr(0)); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout, os.Stderr = f, f
	}
}

// EventLogScript reads boot, shutdown, sleep and wake from the System event log in the pmset line shape, so one
// parser reads both. No admin: the System log is readable by a standard user. (From the Windows reference.)
const EventLogScript = `
$ErrorActionPreference = 'Stop'
$since = (Get-Date).AddDays(-90)
$rows = Get-WinEvent -FilterHashtable @{ LogName = 'System'; StartTime = $since;
    ProviderName = @('Microsoft-Windows-Power-Troubleshooter', 'Microsoft-Windows-Kernel-Power', 'Microsoft-Windows-Kernel-General');
    Id = @(1, 42, 12, 13) } -ErrorAction SilentlyContinue |
    ForEach-Object {
        $t = $null
        if ($_.ProviderName -eq 'Microsoft-Windows-Power-Troubleshooter' -and $_.Id -eq 1) { $t = 'Wake' }
        elseif ($_.ProviderName -eq 'Microsoft-Windows-Kernel-Power' -and $_.Id -eq 42) { $t = 'Sleep' }
        elseif ($_.ProviderName -eq 'Microsoft-Windows-Kernel-General' -and $_.Id -eq 12) { $t = 'Wake' }
        elseif ($_.ProviderName -eq 'Microsoft-Windows-Kernel-General' -and $_.Id -eq 13) { $t = 'Sleep' }
        if ($t) { [pscustomobject]@{ At = $_.TimeCreated; Type = $t; Id = $_.Id } }
    }
foreach ($r in ($rows | Sort-Object At)) {
    $stamp = $r.At.ToString('yyyy-MM-dd HH:mm:ss ', [Globalization.CultureInfo]::InvariantCulture) + $r.At.ToString('zzz', [Globalization.CultureInfo]::InvariantCulture).Replace(':', '')
    if ($r.Id -eq 12) { $stamp + ' Sleep' + [char]9 + 'previous session ended at boot' }
    $stamp + ' ' + $r.Type + [char]9 + 'event ' + $r.Id
}
`

// ReadEventLog runs the script through Windows PowerShell (standard user) and returns pmset-shaped lines.
func ReadEventLog() (string, error) {
	ps := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	out, errb, err := run(150*time.Second, ps, "-NoProfile", "-NonInteractive", "-Command", EventLogScript)
	if err != nil {
		return "", fmt.Errorf("reading the System event log failed: %v: %s", err, strings.TrimSpace(string(errb)))
	}
	return string(out), nil
}
