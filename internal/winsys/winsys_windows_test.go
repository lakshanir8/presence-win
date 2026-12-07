//go:build windows

package winsys

import (
	"testing"
	"time"

	"github.com/Lakinstinct/cadence-presence-win/internal/presence"
)

// Runs as the standard user on the CI runner: no admin needed for either call.
func TestReaderReadsIdleSecondsWithoutAdmin(t *testing.T) {
	idle, _, err := Reader{}.Read()
	if err != nil {
		t.Fatal(err)
	}
	if idle < 0 || idle > 60*60*24*60 {
		t.Fatalf("idle out of range: %v", idle)
	}
}

func TestSessionSourceStartsAndStopsCleanly(t *testing.T) {
	s := &SessionSource{}
	s.Start(func(presence.Event) {})
	done := make(chan struct{})
	go func() { s.Stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Stop hung")
	}
}
