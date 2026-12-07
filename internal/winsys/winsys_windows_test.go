//go:build windows

package winsys

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lakshanir8/presence-win/internal/presence"
	"github.com/lakshanir8/presence-win/internal/wintest"
)

// These run as the CI runner's own user against the real Windows APIs.

func TestReaderReadsIdleSecondsWithoutAdmin(t *testing.T) {
	idle, _, err := Reader{}.Read()
	if err != nil {
		t.Fatal(err)
	}
	if idle < 0 || idle > 60*60*24*60 {
		t.Fatalf("idle out of range: %v", idle)
	}
}

// Real input resets the real idle clock: this is what the sampler's samples are made of.
func TestRealInputResetsTheIdleClock(t *testing.T) {
	time.Sleep(6 * time.Second) // make sure it was not already fresh
	before, _, err := Reader{}.Read()
	if err != nil {
		t.Fatal(err)
	}
	wintest.Input()
	time.Sleep(300 * time.Millisecond)
	after, _, err := Reader{}.Read()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("idle before %.1f s, after input %.1f s", before, after)
	if after >= 5 {
		t.Fatalf("idle after real input should be under the 5 s active threshold, got %.1f", after)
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

// The real hidden window, sent the real Windows messages, produces the right events.
func TestSessionWindowMapsWindowsMessagesToPresenceEvents(t *testing.T) {
	ch := make(chan presence.Event, 32)
	ended := make(chan struct{}, 1)
	s := &SessionSource{OnEndSession: func() { ended <- struct{}{} }}
	s.Start(func(e presence.Event) { ch <- e })
	defer s.Stop()
	h := wintest.Window("CadencePresenceSink")
	if h == 0 {
		t.Fatal("hidden window not found")
	}
	cases := []struct {
		msg    uint32
		wParam uintptr
		want   presence.Kind
	}{
		{wmWTSSessionChange, wtsSessionLock, presence.KindLock},
		{wmWTSSessionChange, wtsSessionUnlock, presence.KindUnlock},
		{wmWTSSessionChange, wtsConsoleDisconnect, presence.KindSessionResigned},
		{wmWTSSessionChange, wtsRemoteDisconnect, presence.KindSessionResigned},
		{wmWTSSessionChange, wtsConsoleConnect, presence.KindSessionActive},
		{wmWTSSessionChange, wtsRemoteConnect, presence.KindSessionActive},
		{wmPowerBroadcast, pbtAPMSuspend, presence.KindSleep},
		{wmPowerBroadcast, pbtAPMResumeAutomatic, presence.KindWake},
		{wmEndSession, 1, presence.KindPowerOff},
	}
	for _, c := range cases {
		wintest.Send(h, c.msg, c.wParam, 0)
		select {
		case e := <-ch:
			if e.Kind != c.want {
				t.Fatalf("msg %#x/%d: got %s want %s", c.msg, c.wParam, e.Kind, c.want)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("msg %#x/%d: no event", c.msg, c.wParam)
		}
	}
	select {
	case <-ended:
	case <-time.After(3 * time.Second):
		t.Fatal("OnEndSession not called for WM_ENDSESSION")
	}
	// Messages that must not produce events: cancelled end session, other session changes, other power events.
	wintest.Send(h, wmEndSession, 0, 0)
	wintest.Send(h, wmWTSSessionChange, wtsSessionLogon, 0)
	wintest.Send(h, wmPowerBroadcast, 0x0A, 0) // PBT_APMPOWERSTATUSCHANGE
	select {
	case e := <-ch:
		t.Fatalf("unexpected event %s", e.Kind)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRestrictToCurrentUserLeavesOnlyThisUser(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Cadence")
	if err := os.MkdirAll(filepath.Join(dir, "state"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := RestrictToCurrentUser(dir); err != nil {
		t.Fatal(err)
	}
	sid, err := CurrentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := ACLEntries(dir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("entries %v %v", entries, err)
	}
	t.Logf("ACL: %q (user %s)", entries, sid)
	for _, e := range entries {
		l := strings.ToLower(e)
		for _, bad := range []string{"everyone", "builtin\\users", "authenticated users", "nt authority\\system", "builtin\\administrators"} {
			if strings.Contains(l, bad) {
				t.Fatalf("too open: %s", e)
			}
		}
	}
	// Still ours: we can write and read inside, and children inherit the restriction.
	f := filepath.Join(dir, "state", "x.json")
	if err := os.WriteFile(f, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	child, _ := ACLEntries(f)
	if len(child) != len(entries) {
		t.Fatalf("child ACL %v differs from folder %v", child, entries)
	}
}

func TestSingleInstanceMutex(t *testing.T) {
	// The first caller in a fresh process gets it; a second try in the same session sees it is taken.
	ok1, err := SingleInstance("CadencePresenceTest" + t.Name())
	if err != nil || !ok1 {
		t.Fatalf("first: %v %v", ok1, err)
	}
	ok2, err := SingleInstance("CadencePresenceTest" + t.Name())
	if err != nil || ok2 {
		t.Fatalf("second should be refused: %v %v", ok2, err)
	}
}

func TestStopEventRoundTrip(t *testing.T) {
	if IsRunning() {
		t.Skip("a copy is running")
	}
	ev, err := CreateStopEvent()
	if err != nil {
		t.Fatal(err)
	}
	if !IsRunning() || ev.Wait(10*time.Millisecond) {
		t.Fatal("event should exist and be unsignalled")
	}
	if !SignalStop() || !ev.Wait(time.Second) {
		t.Fatal("signal not seen")
	}
}

func TestAutostartInstallsAndRemovesPerUserRunEntry(t *testing.T) {
	if Autostart() != "" {
		t.Skip("already installed on this machine")
	}
	if err := InstallAutostart(`C:\Tools\cadence-presence.exe`, "run", "--tz", "Asia/Kolkata"); err != nil {
		t.Fatal(err)
	}
	defer UninstallAutostart()
	got := Autostart()
	if got != `"C:\Tools\cadence-presence.exe" run --tz Asia/Kolkata` {
		t.Fatalf("registered %q", got)
	}
	if err := UninstallAutostart(); err != nil || Autostart() != "" {
		t.Fatalf("remove: %v %q", err, Autostart())
	}
	if err := UninstallAutostart(); err != nil { // removing twice is fine
		t.Fatal(err)
	}
}

func TestEventLogIsReadableByAStandardUserCall(t *testing.T) {
	text, err := ReadEventLog()
	if err != nil {
		t.Fatal(err)
	}
	cal := presence.StandardCalendar(time.Local)
	r := presence.NewPowerLogParser(cal).Parse(text, time.Now())
	t.Logf("event log: %d bytes, %d events, %d spans, %d malformed", len(text), r.Events, len(r.Spans), r.Malformed)
	if r.Malformed != 0 {
		t.Fatalf("the Windows script must write lines the parser reads, %d malformed", r.Malformed)
	}
}

func TestTimeZoneKeyIsReadable(t *testing.T) {
	if k := TimeZoneKey(); k == "" {
		t.Fatal("empty time zone key")
	} else {
		t.Log("time zone key:", k)
	}
}
