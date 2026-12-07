package presence

import (
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

// Ports of PowerLogTests.swift and PresenceBackfillTests.swift. The Mac fixtures were not exported, so the logs
// here are written to the shape and expectations of those tests.

var nyc, _ = time.LoadLocation("America/New_York")

func noon(day string, loc *time.Location) time.Time {
	d, _ := time.ParseInLocation("2006-01-02", day, loc)
	return time.Date(d.Year(), d.Month(), d.Day(), 12, 0, 0, 0, loc)
}

func shown(r PowerLogResult, loc *time.Location) []string {
	var o []string
	for _, s := range r.Spans {
		o = append(o, fmt.Sprintf("%s %s-%s", s.Day, s.Start.In(loc).Format("15:04:05-07:00"), s.End.In(loc).Format("15:04:05-07:00")))
	}
	return o
}

func plParse(text string, loc *time.Location, today string) PowerLogResult {
	return NewPowerLogParser(StandardCalendar(loc)).Parse(text, noon(today, loc))
}

func lines(l ...string) string { return strings.Join(l, "\n") + "\n" }

const normalDay = "Sleep/Wake log header ignored\n\n" +
	"2026-10-27 09:05:12 +0530 Wake\tWake from Normal Sleep\n" +
	"2026-10-27 12:30:00 +0530 Sleep\tEntering Sleep\n" +
	"2026-10-27 13:10:44 +0530 Wake\tWake\n" +
	"2026-10-27 18:20:09 +0530 Sleep\tEntering Sleep\n"

func same(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

func TestPowerLogNormalDay(t *testing.T) {
	r := plParse(normalDay, kol, "2026-11-05")
	same(t, shown(r, kol), []string{"2026-10-27 09:05:12+05:30-12:30:00+05:30", "2026-10-27 13:10:44+05:30-18:20:09+05:30"})
	if r.Malformed != 0 {
		t.Fatal("malformed")
	}
}

func TestPowerLogOvernightSplitsAtTheBoundary(t *testing.T) {
	r := plParse(lines(
		"2026-10-27 22:00:03 +0530 Wake\tx",
		"2026-10-28 03:30:00 +0530 Notification\tDisplay is turned off",
		"2026-10-28 03:45:00 +0530 Notification\tDisplay is turned on",
		"2026-10-28 05:30:00 +0530 Sleep\tx"), kol, "2026-11-05")
	// Awake 22:00 to 03:30, display off, on again 03:45, sleep 05:30. The boundary at 04:00 splits the last part.
	same(t, shown(r, kol), []string{"2026-10-27 22:00:03+05:30-03:30:00+05:30", "2026-10-27 03:45:00+05:30-04:00:00+05:30", "2026-10-28 04:00:00+05:30-05:30:00+05:30"})
}

func TestPowerLogDarkWakeIsIgnored(t *testing.T) {
	r := plParse(lines(
		"2026-10-27 09:00:00 +0530 Wake\tx",
		"2026-10-27 09:40:00 +0530 Sleep\tx",
		"2026-10-27 09:45:00 +0530 DarkWake\tmaintenance",
		"2026-10-27 09:50:00 +0530 Sleep\tmaintenance",
		"2026-10-27 09:52:40 +0530 Notification\tDisplay is turned on",
		"2026-10-27 09:58:00 +0530 Sleep\tx",
		"2026-10-27 14:00:00 +0530 Wake\tx",
		"2026-10-27 15:00:00 +0530 Sleep\tx"), kol, "2026-11-05")
	same(t, shown(r, kol), []string{"2026-10-27 09:00:00+05:30-09:40:00+05:30", "2026-10-27 09:52:40+05:30-09:58:00+05:30", "2026-10-27 14:00:00+05:30-15:00:00+05:30"})
}

func TestPowerLogDisplayOnAndOff(t *testing.T) {
	r := plParse(lines(
		"2026-10-27 09:00:00 +0530 Notification\tDisplay is turned on",
		"2026-10-27 09:00:05 +0530 Notification\tDisplay is turned on",
		"2026-10-27 11:00:00 +0530 Notification\tDisplay is turned off",
		"2026-10-27 11:00:09 +0530 Notification\tDisplay is turned off",
		"2026-10-27 11:20:00 +0530 Notification\tDisplay is turned on",
		"2026-10-27 11:20:30 +0530 Notification\tDisplay is turned off",
		"2026-10-27 12:00:00 +0530 Notification\tDisplay is turned on",
		"2026-10-27 13:00:00 +0530 Notification\tDisplay is turned off"), kol, "2026-11-05")
	// The 30 second blink at 11:20 is dropped; the duplicate on and off lines change nothing.
	same(t, shown(r, kol), []string{"2026-10-27 09:00:00+05:30-11:00:00+05:30", "2026-10-27 12:00:00+05:30-13:00:00+05:30"})
}

func TestPowerLogDaylightSavingDay(t *testing.T) {
	r := plParse(lines(
		"2026-10-31 20:00:00 -0400 Wake\tx",
		"2026-11-01 00:30:00 -0400 Sleep\tx",
		"2026-11-01 00:45:00 -0400 Wake\tx",
		"2026-11-01 01:30:00 -0500 Sleep\tx",
		"2026-11-01 08:00:00 -0500 Wake\tx",
		"2026-11-01 17:00:00 -0500 Sleep\tx"), nyc, "2026-11-05")
	same(t, shown(r, nyc), []string{"2026-10-31 20:00:00-04:00-00:30:00-04:00", "2026-10-31 00:45:00-04:00-01:30:00-05:00", "2026-11-01 08:00:00-05:00-17:00:00-05:00"})
	// The fall-back hour counts: 00:45 EDT to 01:30 EST is 105 minutes of real time.
	if d := r.Spans[1].End.Sub(r.Spans[1].Start); d != 105*time.Minute {
		t.Fatalf("second span %v", d)
	}
	if r.Spans[0].Day != "2026-10-31" || r.Spans[1].Day != "2026-10-31" || r.Spans[2].Day != "2026-11-01" {
		t.Fatalf("days %+v", r.Spans)
	}
}

func TestPowerLogMalformedLinesAreSkippedAndCounted(t *testing.T) {
	r := plParse(lines(
		"2026-10-27 09:00:00 +0530 Wake\tx",
		"2026-13-27 09:00:00 +0530 Wake\tbad month",
		"2026-10-27 25:00:00 +0530 Wake\tbad hour",
		"2026-10-27 09:00:00 0530 Wake\tno sign",
		"2026-10-27 09:0",
		"not a date line at all",
		"2026-10-27 12:00:00 +0530 Sleep\tx"), kol, "2026-11-05")
	same(t, shown(r, kol), []string{"2026-10-27 09:00:00+05:30-12:00:00+05:30"})
	if r.Malformed != 4 {
		t.Fatalf("malformed=%d", r.Malformed)
	}
}

func TestPowerLogUnsortedInputIsSortedByInstant(t *testing.T) {
	r := plParse(lines("2026-10-27 12:00:00 +0530 Sleep\tx", "2026-10-27 09:00:00 +0530 Wake\tx", "2026-10-27 09:00:00 +0530 Wake\tduplicate"), kol, "2026-11-05")
	same(t, shown(r, kol), []string{"2026-10-27 09:00:00+05:30-12:00:00+05:30"})
}

func TestPowerLogMixedOffsetsAreInstants(t *testing.T) {
	// 09:00 +0530 is 03:30 UTC; 08:30 +0100 is 07:30 UTC.
	r := plParse(lines("2026-10-27 09:00:00 +0530 Wake\tx", "2026-10-27 08:30:00 +0100 Sleep\tx"), kol, "2026-11-05")
	if len(r.Spans) != 1 || r.Spans[0].End.Sub(r.Spans[0].Start) != 4*time.Hour {
		t.Fatalf("%+v", r.Spans)
	}
}

func TestPowerLogUnterminatedIntervalIsDroppedUnlessToday(t *testing.T) {
	p := NewPowerLogParser(StandardCalendar(kol))
	text := "2026-10-27 09:00:00 +0530 Wake\tx\n"
	if r := p.Parse(text, noon("2026-10-29", kol)); len(r.Spans) != 0 {
		t.Fatal("old open interval kept")
	}
	r := p.Parse(text, noon("2026-10-27", kol).Add(3*time.Hour))
	same(t, shown(r, kol), []string{"2026-10-27 09:00:00+05:30-15:00:00+05:30"})
}

func TestPowerLogSecondWakeWithoutSleepKeepsOneInterval(t *testing.T) {
	r := plParse(lines("2026-10-27 09:00:00 +0530 Wake\tx", "2026-10-27 13:00:00 +0530 Wake\tx", "2026-10-27 14:00:00 +0530 Sleep\tx"), kol, "2026-11-05")
	same(t, shown(r, kol), []string{"2026-10-27 09:00:00+05:30-14:00:00+05:30"})
}

func TestPowerLogEventsAfterNowAreIgnored(t *testing.T) {
	now := at("2026-10-27", 10, 0)
	r := NewPowerLogParser(StandardCalendar(kol)).Parse(lines("2026-10-27 09:00:00 +0530 Wake\tx", "2026-10-27 12:00:00 +0530 Sleep\tx"), now)
	same(t, shown(r, kol), []string{"2026-10-27 09:00:00+05:30-10:00:00+05:30"})
}

func TestPowerLogDayTable(t *testing.T) {
	r := plParse(normalDay, kol, "2026-11-05")
	tb := SummarizePowerLog(r.Spans, kol)
	if len(tb) != 1 || tb[0].Day != "2026-10-27" || tb[0].First != "2026-10-27T09:05:12+05:30" || tb[0].Last != "2026-10-27T18:20:09+05:30" || tb[0].Spans != 2 {
		t.Fatalf("%+v", tb)
	}
}

// PowerShell output shape of the Windows script: Sleep line for a boot, Wake for resume.
func TestPowerLogReadsTheWindowsEventLogShape(t *testing.T) {
	r := plParse(lines(
		"2026-10-27 08:55:00 +0530 Sleep\tprevious session ended at boot",
		"2026-10-27 08:55:00 +0530 Wake\tevent 12",
		"2026-10-27 12:00:00 +0530 Sleep\tevent 42",
		"2026-10-27 12:40:00 +0530 Wake\tevent 1",
		"2026-10-27 17:30:00 +0530 Sleep\tevent 13"), kol, "2026-11-05")
	same(t, shown(r, kol), []string{"2026-10-27 08:55:00+05:30-12:00:00+05:30", "2026-10-27 12:40:00+05:30-17:30:00+05:30"})
}

// --- backfill (PresenceBackfillTests)

func bfWriter(t *testing.T) (*SpoolWriter, time.Time) {
	return &SpoolWriter{Dir: filepath.Join(t.TempDir(), "spool"), Cal: StandardCalendar(kol)}, noon("2026-10-30", kol)
}

func TestBackfillWritesPowerlogSpansAndDerivesActivity(t *testing.T) {
	w, now := bfWriter(t)
	res, err := w.Backfill(plParse(normalDay, kol, "2026-10-30").Spans, now)
	if err != nil || res.Written != 2 || res.Skipped != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	got := spoolLines(t, w.Dir, "2026-10-27")
	if len(got) != 2 || !strings.Contains(got[0], `"source":"powerlog"`) || !strings.Contains(got[0], `"start":"2026-10-27T09:05:12+05:30"`) || !strings.Contains(got[1], `"end":"2026-10-27T18:20:09+05:30"`) {
		t.Fatalf("%q", got)
	}
}

func TestBackfillSecondRunWritesNothing(t *testing.T) {
	w, now := bfWriter(t)
	in := plParse(lines(
		"2026-10-27 22:00:03 +0530 Wake\tx",
		"2026-10-28 03:30:00 +0530 Notification\tDisplay is turned off",
		"2026-10-28 03:45:00 +0530 Notification\tDisplay is turned on",
		"2026-10-28 05:30:00 +0530 Sleep\tx"), kol, "2026-10-30").Spans
	first, _ := w.Backfill(in, now)
	second, err := w.Backfill(in, now)
	if first.Written != 3 || second.Written != 0 || second.Skipped != 3 || err != nil {
		t.Fatalf("%+v %+v %v", first, second, err)
	}
}

func TestBackfillDuplicatesInOneBatchAreWrittenOnce(t *testing.T) {
	w, now := bfWriter(t)
	in := plParse(normalDay, kol, "2026-10-30").Spans
	res, _ := w.Backfill(append(append([]PowerLogSpan{}, in...), in...), now)
	if res.Written != 2 || res.Skipped != 2 {
		t.Fatalf("%+v", res)
	}
}

func TestBackfillFutureDaysAreRefusedAndNothingIsWritten(t *testing.T) {
	w, now := bfWriter(t)
	in := plParse(normalDay, kol, "2026-10-30").Spans
	later := at("2026-10-31", 9, 0)
	in = append(in, PowerLogSpan{"2026-10-31", later, later.Add(time.Hour)})
	if _, err := w.Backfill(in, now); err == nil {
		t.Fatal("expected refusal")
	}
	if len(spoolLines(t, w.Dir, "2026-10-27")) != 0 {
		t.Fatal("something was written")
	}
}

func TestBackfillSpanEndingInTheFutureIsRefused(t *testing.T) {
	w, now := bfWriter(t)
	s := at("2026-10-30", 11, 0)
	if _, err := w.Backfill([]PowerLogSpan{{"2026-10-30", s, s.Add(2 * time.Hour)}}, now); err == nil {
		t.Fatal("expected refusal")
	}
}

func TestBackfillEmptyInputWritesNothing(t *testing.T) {
	w, now := bfWriter(t)
	if res, err := w.Backfill(nil, now); err != nil || res.Written != 0 {
		t.Fatal("not empty")
	}
}
