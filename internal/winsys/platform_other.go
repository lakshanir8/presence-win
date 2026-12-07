//go:build !windows

package winsys

import (
	"errors"
	"os"
	"time"
)

func RestrictToCurrentUser(dir string) error { return os.Chmod(dir, 0o700) }
func ACLEntries(string) ([]string, error)    { return nil, errors.New("Windows only") }
func SingleInstance(string) (bool, error)    { return true, nil }

type StopEvent struct{}

func CreateStopEvent() (*StopEvent, error)     { return &StopEvent{}, nil }
func (*StopEvent) Wait(d time.Duration) bool   { time.Sleep(d); return false }
func SignalStop() bool                         { return false }
func InstallAutostart(string, ...string) error { return errors.New("Windows only") }
func UninstallAutostart() error                { return errors.New("Windows only") }
func Autostart() string                        { return "" }
func AttachParentConsole()                     {}
func ReadEventLog() (string, error) {
	return "", errors.New("the System event log needs Windows; use --file")
}

func IsRunning() bool     { return false }
func TimeZoneKey() string { return "" }
