package presence

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"
	_ "time/tzdata"
)

// Ports of PresenceMachineTests.swift (SPEC 8.4), fed synthetic streams in Asia/Kolkata.
var kol, _ = time.LoadLocation("Asia/Kolkata")

func at(date string, h, m int, s ...int) time.Time {
	d, _ := time.ParseInLocation("2006-01-02", date, kol)
	t := time.Date(d.Year(), d.Month(), d.Day(), h, m, 0, 0, kol)
	if len(s) > 0 {
		t = t.Add(time.Duration(s[0]) * time.Second)
	}
	return t
}

type run struct {
	t       *testing.T
	m       Machine
	cal     FixedCalendar
	outputs []Output
}

func newRun(t *testing.T) *run {
	return &run{t: t, m: NewMachine(StandardRules), cal: StandardCalendar(kol)}
}
func (r *run) send(e Event, t time.Time) { r.outputs = append(r.outputs, r.m.Handle(e, t, r.cal)...) }
func (r *run) active(from, to time.Time, step ...time.Duration) {
	st := 30 * time.Second
	if len(step) > 0 {
		st = step[0]
	}
	for t := from; !t.After(to); t = t.Add(st) {
		r.send(Sample(0, true), t)
	}
}
func (r *run) locked(from, to time.Time) {
	for t := from; !t.After(to); t = t.Add(30 * time.Second) {
		r.send(Sample(0, false), t)
	}
}
func (r *run) spans() (o []Output) {
	for _, x := range r.outputs {
		if x.Kind == OutSpan {
			o = append(o, x)
		}
	}
	return
}
func (r *run) starts() (o []Output) {
	for _, x := range r.outputs {
		if x.Kind == OutDayStarted {
			o = append(o, x)
		}
	}
	return
}
func span(a, b time.Time, src ...Source) Output {
	s := SourceInput
	if len(src) > 0 {
		s = src[0]
	}
	return Output{Kind: OutSpan, Start: a, End: b, Source: s}
}
func started(day string, t time.Time) Output {
	return Output{Kind: OutDayStarted, Day: day, Zone: "Asia/Kolkata", At: t}
}
func eq(t *testing.T, got, want []Output) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d outputs, want %d\n got: %+v\nwant: %+v", len(got), len(want), got, want)
	}
	for i := range got {
		g, w := got[i], want[i]
		if g.Kind != w.Kind || !g.Start.Equal(w.Start) || !g.End.Equal(w.End) || g.Source != w.Source || g.Day != w.Day || g.Zone != w.Zone || !g.At.Equal(w.At) {
			t.Fatalf("output %d differs\n got: %+v\nwant: %+v", i, g, w)
		}
	}
}

func TestOpensAtInputAndClosesAtTheLastActivityAfterFiveMinutes(t *testing.T) {
	r := newRun(t)
	r.send(Sample(2, true), at("2026-10-29", 9, 0, 2))
	eq(t, r.outputs, []Output{started("2026-10-29", at("2026-10-29", 9, 0))})
	r.active(at("2026-10-29", 9, 0, 30), at("2026-10-29", 10, 0))
	r.send(Sample(120, true), at("2026-10-29", 10, 2))
	r.send(Sample(240, true), at("2026-10-29", 10, 4))
	eq(t, r.spans(), nil)
	r.send(Sample(360, true), at("2026-10-29", 10, 6))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))})
	if r.m.IsOpen() {
		t.Fatal("span should be closed")
	}
}

func TestFourMinutesFiftyNineIdleKeepsTheSpanAndFiveMinutesClosesIt(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 9, 30))
	r.send(Sample(299, true), at("2026-10-29", 9, 34, 59))
	eq(t, r.spans(), nil)
	if !r.m.IsOpen() {
		t.Fatal("open expected")
	}
	r.active(at("2026-10-29", 9, 35), at("2026-10-29", 9, 40))
	r.send(Sample(300, true), at("2026-10-29", 9, 45))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 9, 40))})
}

func TestIdleInputDoesNotOpenASpan(t *testing.T) {
	r := newRun(t)
	r.send(Sample(5, true), at("2026-10-29", 9, 0))
	r.send(Sample(40, true), at("2026-10-29", 9, 1))
	eq(t, r.outputs, nil)
	if r.m.IsOpen() {
		t.Fatal("must not open")
	}
}

func TestBadSamplesAreIgnored(t *testing.T) {
	r := newRun(t)
	r.send(Sample(-1, true), at("2026-10-29", 9, 0))
	r.send(Sample(math.NaN(), true), at("2026-10-29", 9, 0, 30))
	r.send(Sample(math.Inf(1), true), at("2026-10-29", 9, 1))
	eq(t, r.outputs, nil)
}

func TestASpanAcrossTheBoundaryIsCutAt0400AndTheNewDayStarts(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-30", 3, 0), at("2026-10-30", 5, 0))
	r.send(Sample(300, true), at("2026-10-30", 5, 5))
	eq(t, r.spans(), []Output{span(at("2026-10-30", 3, 0), at("2026-10-30", 4, 0)), span(at("2026-10-30", 4, 0), at("2026-10-30", 5, 0))})
	eq(t, r.starts(), []Output{started("2026-10-29", at("2026-10-30", 3, 0)), started("2026-10-30", at("2026-10-30", 4, 0))})
}

func TestASpanAcrossMidnightStaysOnOneDay(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 23, 0), at("2026-10-30", 1, 0))
	r.send(Sample(300, true), at("2026-10-30", 1, 5))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 23, 0), at("2026-10-30", 1, 0))})
	eq(t, r.starts(), []Output{started("2026-10-29", at("2026-10-29", 23, 0))})
}

func TestASpanAcrossMidnightAndTheBoundaryIsCutOnlyAtTheBoundary(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 22, 0), at("2026-10-30", 4, 30), 60*time.Second)
	r.send(Sample(300, true), at("2026-10-30", 4, 35))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 22, 0), at("2026-10-30", 4, 0)), span(at("2026-10-30", 4, 0), at("2026-10-30", 4, 30))})
	if len(r.starts()) != 2 {
		t.Fatalf("starts=%d", len(r.starts()))
	}
}

func TestAnOvernightAwakeMachineWithNoInputDoesNotStartADay(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 19, 0), at("2026-10-29", 20, 0))
	for tt := at("2026-10-29", 20, 1); !tt.After(at("2026-10-30", 9, 0)); tt = tt.Add(time.Minute) {
		r.send(Sample(tt.Sub(at("2026-10-29", 20, 0)).Seconds(), true), tt)
	}
	eq(t, r.spans(), []Output{span(at("2026-10-29", 19, 0), at("2026-10-29", 20, 0))})
	eq(t, r.starts(), []Output{started("2026-10-29", at("2026-10-29", 19, 0))})
}

func TestSleepClosesAtTheEventAndWakeReopensOnTheNextInput(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 9, 30))
	r.send(Simple(KindSleep), at("2026-10-29", 9, 32))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 9, 32))})
	r.send(Simple(KindWake), at("2026-10-29", 10, 0))
	r.send(Sample(20, true), at("2026-10-29", 10, 0, 30))
	if r.m.IsOpen() {
		t.Fatal("not open")
	}
	r.send(Sample(1, true), at("2026-10-29", 10, 1))
	if !r.m.IsOpen() {
		t.Fatal("open")
	}
	r.send(Simple(KindSleep), at("2026-10-29", 10, 3))
	s := r.spans()
	eq(t, s[len(s)-1:], []Output{span(at("2026-10-29", 10, 0, 59), at("2026-10-29", 10, 3), SourceWake)})
	if len(r.starts()) != 1 {
		t.Fatal("one start")
	}
}

func TestSleepAfterFiveMinutesWithoutInputClosesAtTheLastInput(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 9, 30))
	r.send(Sample(60, true), at("2026-10-29", 9, 31))
	r.send(Sample(240, true), at("2026-10-29", 9, 34))
	r.send(Simple(KindSleep), at("2026-10-29", 9, 35, 30))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 9, 30))})
}

func TestASampleAfterAMissedWakeCountsAsAWake(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 9, 10))
	r.send(Simple(KindSleep), at("2026-10-29", 9, 11))
	r.active(at("2026-10-29", 9, 30), at("2026-10-29", 9, 39))
	r.send(Simple(KindPowerOff), at("2026-10-29", 9, 40))
	s := r.spans()
	eq(t, s[len(s)-1:], []Output{span(at("2026-10-29", 9, 30), at("2026-10-29", 9, 40), SourceWake)})
}

func TestLockAt1300AndUnlockAt1400(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 12, 0), at("2026-10-29", 12, 59, 30))
	r.send(Simple(KindLock), at("2026-10-29", 13, 0))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 12, 0), at("2026-10-29", 13, 0))})
	r.locked(at("2026-10-29", 13, 59), at("2026-10-29", 13, 59, 30))
	if r.m.IsOpen() {
		t.Fatal("locked input is not work")
	}
	r.send(Simple(KindUnlock), at("2026-10-29", 14, 0))
	r.active(at("2026-10-29", 14, 0, 10), at("2026-10-29", 15, 0))
	r.send(Simple(KindLock), at("2026-10-29", 15, 1))
	s := r.spans()
	eq(t, s[len(s)-1:], []Output{span(at("2026-10-29", 14, 0, 10), at("2026-10-29", 15, 1), SourceUnlock)})
	if len(r.starts()) != 1 {
		t.Fatal("one start")
	}
}

func TestSamplesCarryTheLockStateWhenANotificationIsMissed(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 12, 0), at("2026-10-29", 12, 30))
	r.send(Sample(0, false), at("2026-10-29", 12, 31))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 12, 0), at("2026-10-29", 12, 31))})
	r.send(Sample(0, false), at("2026-10-29", 12, 32))
	if len(r.spans()) != 1 {
		t.Fatal("still one span")
	}
	r.send(Sample(0, true), at("2026-10-29", 12, 33))
	r.send(Simple(KindStop), at("2026-10-29", 12, 36))
	s := r.spans()
	eq(t, s[len(s)-1:], []Output{span(at("2026-10-29", 12, 33), at("2026-10-29", 12, 36), SourceUnlock)})
}

func TestFastUserSwitchingActsAsLockAndUnlock(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 12, 0), at("2026-10-29", 12, 30))
	r.send(Simple(KindSessionResigned), at("2026-10-29", 12, 31))
	r.locked(at("2026-10-29", 12, 32), at("2026-10-29", 12, 40))
	r.send(Simple(KindSessionActive), at("2026-10-29", 12, 45))
	r.send(Sample(0, true), at("2026-10-29", 12, 45, 30))
	r.send(Simple(KindLock), at("2026-10-29", 12, 50))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 12, 0), at("2026-10-29", 12, 31)),
		span(at("2026-10-29", 12, 45, 30), at("2026-10-29", 12, 50), SourceUnlock)})
}

func TestABackwardJumpClosesTheSpanAtTheLastInputAndStartsAgain(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))
	r.send(Sample(0, true), at("2026-10-29", 9, 30))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))})
	r.active(at("2026-10-29", 9, 30, 30), at("2026-10-29", 9, 45))
	r.send(Simple(KindStop), at("2026-10-29", 9, 46))
	s := r.spans()
	eq(t, s[len(s)-1:], []Output{span(at("2026-10-29", 9, 30), at("2026-10-29", 9, 46))})
}

func TestAForwardJumpClosesTheSpanAtTheLastInputBeforeIt(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))
	r.send(Sample(0, true), at("2026-10-29", 12, 0))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))})
	if !r.m.IsOpen() {
		t.Fatal("reopened")
	}
	r.send(Simple(KindStop), at("2026-10-29", 12, 3))
	s := r.spans()
	eq(t, s[len(s)-1:], []Output{span(at("2026-10-29", 12, 0), at("2026-10-29", 12, 3))})
}

func TestAGapUnderFiveMinutesIsNotAJump(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))
	r.send(Sample(0, true), at("2026-10-29", 10, 4, 59))
	r.send(Simple(KindStop), at("2026-10-29", 10, 5, 30))
	eq(t, r.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 10, 5, 30))})
}

func TestARestoredSnapshotClosesAStaleSpanAtItsLastInput(t *testing.T) {
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))
	b, err := json.Marshal(r.m)
	if err != nil {
		t.Fatal(err)
	}
	var back Machine
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !back.Equal(r.m) {
		t.Fatalf("round trip differs: %s", b)
	}
	// The app crashed: no close event. The next launch restores the snapshot.
	rr := &run{t: t, m: back, cal: r.cal}
	rr.send(Sample(0, true), at("2026-10-29", 10, 40))
	eq(t, rr.spans(), []Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 10, 0))})
	if len(rr.starts()) != 0 {
		t.Fatal("no new day start after restore")
	}
}

func TestTheSameStreamGivesTheSameOutputs(t *testing.T) {
	stream := func() []Output {
		r := newRun(t)
		r.active(at("2026-10-29", 9, 0), at("2026-10-29", 9, 20))
		r.send(Simple(KindLock), at("2026-10-29", 9, 21))
		r.send(Simple(KindUnlock), at("2026-10-29", 9, 40))
		r.active(at("2026-10-30", 3, 50), at("2026-10-30", 4, 10))
		r.send(Simple(KindSleep), at("2026-10-30", 4, 11))
		return r.outputs
	}
	a, b := stream(), stream()
	if len(a) == 0 || !reflect.DeepEqual(len(a), len(b)) {
		t.Fatal("empty or different")
	}
	eq(t, a, b)
}

// Compatibility: the saved shape matches the Mac's Codable PresenceMachine (sorted keys, Swift reference dates).
func TestSavedShapeMatchesTheMacCodable(t *testing.T) {
	m := NewMachine(StandardRules)
	b, _ := json.Marshal(m)
	want := `{"asleep":false,"locked":false,"pending":"input","rules":{"activeIdle":5,"closeIdle":300}}`
	if string(b) != want {
		t.Fatalf("got %s", b)
	}
	// 2001-01-01T00:00:00Z is Swift reference date 0.
	f := 0.0
	if got := fromSwift(&f); !got.Equal(time.Date(2001, 1, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("ref date: %v", got)
	}
}
