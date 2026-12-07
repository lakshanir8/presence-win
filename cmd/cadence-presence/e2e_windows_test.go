//go:build windows

package main

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lakshanir8/presence-win/internal/winsys"
	"github.com/lakshanir8/presence-win/internal/wintest"
)

// End to end on real Windows: the release exe (built the same way CI builds it, as a windowsgui program) is started
// as a real process, fed real input, killed like a crash, restarted, paused, stopped and queried.

var exePath string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "cpexe")
	if err != nil {
		panic(err)
	}
	exePath = filepath.Join(dir, "cadence-presence.exe")
	out, err := exec.Command("go", "build", "-trimpath", "-ldflags", "-s -w -H windowsgui", "-o", exePath, ".").CombinedOutput()
	if err != nil {
		panic(string(out))
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func runExe(t *testing.T, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(exePath, args...)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out.String()), code
}

func startExe(t *testing.T, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(exePath, args...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.ProcessState == nil {
			cmd.Process.Kill()
			cmd.Wait()
		}
	})
	return cmd
}

func waitFor(t *testing.T, what string, d time.Duration, f func() bool) {
	t.Helper()
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func waitStopped(t *testing.T) {
	t.Helper()
	waitFor(t, "previous copy to be gone", 15*time.Second, func() bool { return !winsys.IsRunning() })
}

type machineState struct {
	Machine struct {
		Open       *float64 `json:"open"`
		LastInput  *float64 `json:"lastInput"`
		StartedDay string   `json:"startedDay"`
	} `json:"machine"`
	V int `json:"v"`
}

func readState(root string) (machineState, bool) {
	var s machineState
	b, err := os.ReadFile(filepath.Join(root, "state", "presence-machine.json"))
	if err != nil || json.Unmarshal(b, &s) != nil {
		return s, false
	}
	return s, true
}

func spoolAll(root string) []string {
	var out []string
	files, _ := filepath.Glob(filepath.Join(root, "spool", "presence-*.ndjson"))
	for _, f := range files {
		b, _ := os.ReadFile(f)
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			if l != "" {
				out = append(out, l)
			}
		}
	}
	return out
}

func countType(lines []string, typ string) int {
	n := 0
	for _, l := range lines {
		if strings.Contains(l, `"type":"`+typ+`"`) {
			n++
		}
	}
	return n
}

func logText(root string) string {
	b, _ := os.ReadFile(filepath.Join(root, "logs", "presence.log"))
	return string(b)
}

func swiftToUnix(v float64) int64 { return int64(math.Round(v + 978307200)) }

func TestE2EVersionAndHelp(t *testing.T) {
	out, code := runExe(t, "--version")
	if code != 0 || out != "cadence-presence "+version {
		t.Fatalf("%q %d", out, code)
	}
	out, code = runExe(t, "help")
	if code != 0 || !strings.Contains(out, "backfill") {
		t.Fatalf("%q", out)
	}
	if _, code = runExe(t, "nonsense"); code != 2 {
		t.Fatalf("unknown command exit %d", code)
	}
}

func TestE2EDoctor(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Cadence")
	out, code := runExe(t, "doctor", "--root", root)
	t.Log("\n" + out)
	if code != 0 || strings.Contains(out, "FAIL") {
		t.Fatalf("doctor failed (%d)", code)
	}
	for _, d := range []string{"state", "spool", "jobs", "logs"} {
		if st, err := os.Stat(filepath.Join(root, d)); err != nil || !st.IsDir() {
			t.Fatalf("missing SPEC 7.4 folder %s", d)
		}
	}
}

// The full life of a copy: real input opens a span, a hard kill (a crash) leaves the state, the next start resumes the
// same span, and a clean stop closes it at that moment with the original start.
func TestE2ELifecycleCrashResumeAndCleanStop(t *testing.T) {
	waitStopped(t)
	root := filepath.Join(t.TempDir(), "Cadence")
	args := []string{"run", "--root", root, "--control-poll", "500ms"}
	wintest.Input()
	first := startExe(t, args...)
	waitFor(t, "first sample to open a span and save state", 20*time.Second, func() bool {
		s, ok := readState(root)
		return ok && s.Machine.Open != nil && countType(spoolAll(root), "day.started") == 1
	})
	if want := winsys.IANAZone(winsys.TimeZoneKey()); want != "" {
		var found bool
		for _, l := range spoolAll(root) {
			if strings.Contains(l, `"type":"day.started"`) {
				found = strings.Contains(l, `"tz":"`+want+`"`)
				if !found {
					t.Fatalf("day.started should carry the IANA zone %s: %s", want, l)
				}
			}
		}
		if !found {
			t.Fatal("no day.started line")
		}
	}
	before, _ := readState(root)
	if before.V != 1 {
		t.Fatalf("state version %d", before.V)
	}
	t.Logf("state saved after the first event: %+v", before.Machine)

	// Crash: TerminateProcess, no cleanup, no close event.
	if err := first.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	first.Wait()
	waitStopped(t)
	after, ok := readState(root)
	if !ok || after.Machine.Open == nil || *after.Machine.Open != *before.Machine.Open {
		t.Fatalf("crash lost the open span: %+v", after)
	}
	if n := countType(spoolAll(root), "presence.span"); n != 0 {
		t.Fatalf("a crash must not have closed anything, %d spans", n)
	}

	// Restart: resumes the saved machine.
	wintest.Input()
	startExe(t, args...)
	waitFor(t, "restart to resume the saved state", 20*time.Second, func() bool {
		return strings.Contains(logText(root), "resumed saved presence state")
	})
	waitFor(t, "second copy running", 10*time.Second, winsys.IsRunning)
	time.Sleep(1500 * time.Millisecond)

	out, code := runExe(t, "status", "--root", root, "--json")
	var st map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &st) != nil || st["running"] != true {
		t.Fatalf("status: %q %d", out, code)
	}

	// Clean stop closes the span now, keeping the span start from before the crash.
	out, code = runExe(t, "stop", "--root", root)
	if code != 0 || out != "stopped" {
		t.Fatalf("stop: %q %d", out, code)
	}
	lines := spoolAll(root)
	if countType(lines, "presence.span") != 1 || countType(lines, "day.started") != 1 {
		t.Fatalf("spool after stop: %q", lines)
	}
	var span struct{ Start, End, Source string }
	for _, l := range lines {
		if strings.Contains(l, `"presence.span"`) {
			json.Unmarshal([]byte(l), &span)
		}
	}
	start, err := time.Parse("2006-01-02T15:04:05-07:00", span.Start)
	if err != nil {
		t.Fatal(err)
	}
	if d := math.Abs(float64(start.Unix() - swiftToUnix(*before.Machine.Open))); d > 1 {
		t.Fatalf("span start %s is not the span opened before the crash (off by %.0f s)", span.Start, d)
	}
	if span.Source != "input" {
		t.Fatalf("source %q", span.Source)
	}
	end, _ := time.Parse("2006-01-02T15:04:05-07:00", span.End)
	if !end.After(start) {
		t.Fatalf("span %s to %s", span.Start, span.End)
	}
	final, _ := readState(root)
	if final.Machine.Open != nil {
		t.Fatal("state still shows an open span after a clean stop")
	}
	if !strings.Contains(logText(root), "stop requested") {
		t.Fatal("log should say the stop was requested")
	}
	out, _ = runExe(t, "status", "--root", root)
	if !strings.Contains(out, "running:   false") {
		t.Fatalf("%q", out)
	}
}

func TestE2EPauseClosesTheSpanAndResumeResumes(t *testing.T) {
	waitStopped(t)
	root := filepath.Join(t.TempDir(), "Cadence")
	wintest.Input()
	startExe(t, "run", "--root", root, "--control-poll", "300ms")
	waitFor(t, "span open", 20*time.Second, func() bool { s, ok := readState(root); return ok && s.Machine.Open != nil })
	// A span with no whole second in it is not worth a row (the Mac drops it the same way), so let this one last.
	time.Sleep(2500 * time.Millisecond)
	out, code := runExe(t, "pause", "--root", root, "--minutes", "10")
	if code != 0 || !strings.Contains(out, "paused until") {
		t.Fatalf("%q %d", out, code)
	}
	waitFor(t, "pause to close the open span", 10*time.Second, func() bool {
		s, ok := readState(root)
		return ok && s.Machine.Open == nil
	})
	if n := countType(spoolAll(root), "presence.span"); n != 1 {
		t.Fatalf("pause should have written the closed span, got %d: %q\nlog:\n%s", n, spoolAll(root), logText(root))
	}
	out, _ = runExe(t, "status", "--root", root)
	if !strings.Contains(out, "paused until") {
		t.Fatalf("status should show the pause: %q", out)
	}
	if _, code = runExe(t, "pause", "--root", root); code != 2 {
		t.Fatal("pause with no length must be refused")
	}
	if out, code = runExe(t, "resume", "--root", root); code != 0 || out != "capture resumed" {
		t.Fatalf("%q %d", out, code)
	}
	runExe(t, "stop", "--root", root)
}

func TestE2ESecondCopyIsRefused(t *testing.T) {
	waitStopped(t)
	root := filepath.Join(t.TempDir(), "Cadence")
	startExe(t, "run", "--root", root)
	waitFor(t, "first copy", 10*time.Second, winsys.IsRunning)
	out, code := runExe(t, "run", "--root", root)
	if code != 3 || !strings.Contains(out, "already running") {
		t.Fatalf("%q %d", out, code)
	}
	runExe(t, "stop", "--root", root)
}

func TestE2EInstallAndUninstall(t *testing.T) {
	if winsys.Autostart() != "" {
		t.Skip("already installed")
	}
	root := filepath.Join(t.TempDir(), "Cadence")
	out, code := runExe(t, "install", "--root", root)
	if code != 0 || !strings.Contains(out, exePath) {
		t.Fatalf("%q %d", out, code)
	}
	defer winsys.UninstallAutostart()
	reg := winsys.Autostart()
	if !strings.HasPrefix(reg, `"`+exePath+`" run`) || !strings.Contains(reg, root) {
		t.Fatalf("registered %q", reg)
	}
	out, _ = runExe(t, "status", "--root", root)
	if !strings.Contains(out, "autostart: "+reg) {
		t.Fatalf("status: %q", out)
	}
	if out, code = runExe(t, "uninstall"); code != 0 || winsys.Autostart() != "" {
		t.Fatalf("%q %d", out, code)
	}
}

func TestE2EBackfillFromFileIsIdempotent(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Cadence")
	// Two days ago and yesterday, in the machine's zone, with its own offset on each line.
	d := func(back int, h, m int) string {
		return time.Now().AddDate(0, 0, -back).Format("2006-01-02") + " " + time.Date(2000, 1, 1, h, m, 0, 0, time.Local).Format("15:04:05")
	}
	_, off := time.Now().Zone()
	sign := "+"
	if off < 0 {
		sign, off = "-", -off
	}
	offHM := sign + twoDigits(off/3600) + twoDigits(off%3600/60)
	var sb strings.Builder
	lines := []struct {
		back, h, m int
		typ        string
	}{{2, 9, 0, "Wake"}, {2, 12, 0, "Sleep"}, {2, 13, 0, "Wake"}, {2, 18, 0, "Sleep"}, {1, 9, 30, "Wake"}, {1, 17, 30, "Sleep"}}
	for _, l := range lines {
		sb.WriteString(d(l.back, l.h, l.m) + " " + offHM + " " + l.typ + "\tfixture\n")
	}
	sb.WriteString("a header line that is not a log line\n2026-13-45 99:00:00 +0000 Wake\tbroken\n")
	file := filepath.Join(t.TempDir(), "power.log")
	os.WriteFile(file, []byte(sb.String()), 0o600)
	since := time.Now().AddDate(0, 0, -3).Format("2006-01-02")

	out, code := runExe(t, "backfill", "--root", root, "--since", since, "--file", file, "--dry-run", "--json")
	var r struct {
		Spans, Written, Skipped, Malformed int
		DryRun                             bool `json:"dry_run"`
		Source                             string
		Days                               []map[string]any
	}
	if code != 0 || json.Unmarshal([]byte(out), &r) != nil {
		t.Fatalf("%q %d", out, code)
	}
	if r.Spans != 3 || r.Written != 0 || !r.DryRun || r.Malformed != 1 || r.Source != "powerlog" || len(r.Days) != 2 {
		t.Fatalf("dry run: %+v", r)
	}
	if len(spoolAll(root)) != 0 {
		t.Fatal("dry run wrote something")
	}
	out, code = runExe(t, "backfill", "--root", root, "--since", since, "--file", file, "--json")
	json.Unmarshal([]byte(out), &r)
	if code != 0 || r.Written != 3 || r.Skipped != 0 {
		t.Fatalf("first run: %q", out)
	}
	if n := countType(spoolAll(root), "presence.span"); n != 3 {
		t.Fatalf("spool spans %d", n)
	}
	for _, l := range spoolAll(root) {
		if !strings.Contains(l, `"source":"powerlog"`) {
			t.Fatalf("source label: %s", l)
		}
	}
	out, _ = runExe(t, "backfill", "--root", root, "--since", since, "--file", file, "--json")
	r.Written, r.Skipped = 0, 0
	json.Unmarshal([]byte(out), &r)
	if r.Written != 0 || r.Skipped != 3 || countType(spoolAll(root), "presence.span") != 3 {
		t.Fatalf("second run must write nothing: %q", out)
	}
	human, _ := runExe(t, "backfill", "--root", root, "--since", since, "--file", file)
	if !strings.Contains(human, "already recorded") || !strings.Contains(human, "Date        First  Last   Spans") {
		t.Fatalf("human output: %q", human)
	}
	if _, code = runExe(t, "backfill", "--root", root, "--since", "2999-01-01", "--file", file); code != 2 {
		t.Fatal("future --since must be refused")
	}
	if _, code = runExe(t, "backfill", "--root", root, "--file", file); code != 2 {
		t.Fatal("missing --since must be refused")
	}
}

func twoDigits(n int) string { return string([]byte{byte('0' + n/10), byte('0' + n%10)}) }

// The real System event log, read through the real PowerShell path, in dry run: proves the Windows source works for
// a standard user and that its lines are ones the parser accepts.
func TestE2EBackfillReadsTheRealEventLog(t *testing.T) {
	root := filepath.Join(t.TempDir(), "Cadence")
	since := time.Now().AddDate(0, 0, -60).Format("2006-01-02")
	out, code := runExe(t, "backfill", "--root", root, "--since", since, "--dry-run", "--json")
	if code != 0 {
		t.Fatalf("%q %d", out, code)
	}
	var r struct{ Spans, Malformed int }
	if json.Unmarshal([]byte(out), &r) != nil || r.Malformed != 0 {
		t.Fatalf("%q", out)
	}
	t.Logf("real event log: %s", out)
}

// Changing the machine's time zone restarts the tool so workdays follow the new zone (the Mac's calendar honours each
// day's own zone). The runner user is an administrator, so tzutil can change it; if it cannot, the test says so.
func TestE2ETimeZoneChangeRestartsTheTool(t *testing.T) {
	waitStopped(t)
	orig, err := exec.Command("tzutil", "/g").Output()
	if err != nil {
		t.Skip("tzutil not available")
	}
	origZone := strings.TrimSpace(string(orig))
	target := "Tokyo Standard Time"
	if origZone == target {
		target = "India Standard Time"
	}
	root := filepath.Join(t.TempDir(), "Cadence")
	startExe(t, "run", "--root", root, "--tz-poll", "1s")
	waitFor(t, "started", 10*time.Second, winsys.IsRunning)
	if out, err := exec.Command("tzutil", "/s", target).CombinedOutput(); err != nil {
		runExe(t, "stop", "--root", root)
		t.Skipf("cannot change the time zone on this machine: %v %s", err, out)
	}
	defer exec.Command("tzutil", "/s", origZone).Run()
	waitFor(t, "restart after the zone change", 20*time.Second, func() bool {
		l := logText(root)
		return strings.Contains(l, "time zone changed") && strings.Count(l, " started") >= 2
	})
	waitFor(t, "new copy running", 10*time.Second, winsys.IsRunning)
	out, code := runExe(t, "stop", "--root", root)
	if code != 0 {
		t.Fatalf("%q %d", out, code)
	}
	t.Log(logText(root))
}
