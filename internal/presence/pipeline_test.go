package presence

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Behaviour tests for PresencePipeline.swift / PresenceStateFile.swift (SPEC 8.4, 5.2, 7.4).

type fakeClock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *fakeClock) Now() time.Time          { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *fakeClock) Set(t time.Time)         { c.mu.Lock(); c.t = t; c.mu.Unlock() }
func (c *fakeClock) Advance(d time.Duration) { c.mu.Lock(); c.t = c.t.Add(d); c.mu.Unlock() }

type call struct {
	ev Event
	at time.Time
}

// fakeRecorder fails the first n calls (or all, when n < 0) with the given failure.
type fakeRecorder struct {
	mu    sync.Mutex
	calls []call
	okays []call
	fails int
	kind  FailureKind
}

func (r *fakeRecorder) RecordPresence(ev Event, at time.Time) (Write, *StoreFailure) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, call{ev, at})
	if r.fails != 0 {
		if r.fails > 0 {
			r.fails--
		}
		return Write{}, &StoreFailure{r.kind, errors.New("store says no")}
	}
	r.okays = append(r.okays, call{ev, at})
	return Write{}, nil
}

func newPipe(rec Recording, clk Clock, slept *[]time.Duration) *Pipeline {
	var mu sync.Mutex
	return NewPipeline(rec, clk, StandardRetry, func(d time.Duration) { mu.Lock(); *slept = append(*slept, d); mu.Unlock() }, nil)
}

func TestEventsKeepTheirOwnTimesAndOrder(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	rec := &fakeRecorder{}
	var slept []time.Duration
	p := newPipe(rec, clk, &slept)
	for i := 0; i < 5; i++ {
		p.Submit(Sample(float64(i), true))
		clk.Advance(30 * time.Second)
	}
	p.Drain()
	if len(rec.okays) != 5 {
		t.Fatalf("recorded %d", len(rec.okays))
	}
	for i, c := range rec.okays {
		if want := at("2026-10-29", 9, 0).Add(time.Duration(i) * 30 * time.Second); !c.at.Equal(want) || c.ev.Idle != float64(i) {
			t.Fatalf("event %d at %v idle %v", i, c.at, c.ev.Idle)
		}
	}
	p.Stop()
}

func TestARejectedEventIsRetriedWithItsOriginalTimeAndNothingPassesIt(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	rec := &fakeRecorder{fails: 2, kind: FailBusy}
	var slept []time.Duration
	p := newPipe(rec, clk, &slept)
	p.Submit(Simple(KindWake))
	clk.Advance(time.Hour) // the retry happens an hour later; the event must not move
	p.Submit(Sample(0, true))
	p.Drain()
	// calls: wake x3 (2 failures + success), then the sample.
	if len(rec.calls) != 4 {
		t.Fatalf("calls=%d", len(rec.calls))
	}
	for i := 0; i < 3; i++ {
		if rec.calls[i].ev.Kind != KindWake || !rec.calls[i].at.Equal(at("2026-10-29", 9, 0)) {
			t.Fatalf("try %d moved or reordered: %+v", i, rec.calls[i])
		}
	}
	if rec.calls[3].ev.Kind != KindSample || !rec.calls[3].at.Equal(at("2026-10-29", 10, 0)) {
		t.Fatalf("sample: %+v", rec.calls[3])
	}
	if len(slept) != 2 || slept[0] != 2*time.Second || slept[1] != 10*time.Second {
		t.Fatalf("delays %v", slept)
	}
	p.Stop()
}

func TestGivesUpAfterFourTriesAndTheNextEventStillGoesIn(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	rec := &fakeRecorder{fails: 4, kind: FailIO}
	var slept []time.Duration
	p := newPipe(rec, clk, &slept)
	p.Submit(Simple(KindLock))
	p.Submit(Simple(KindUnlock))
	p.Drain()
	if len(rec.calls) != 5 || rec.calls[4].ev.Kind != KindUnlock || len(rec.okays) != 1 {
		t.Fatalf("calls=%d okays=%d", len(rec.calls), len(rec.okays))
	}
	if len(slept) != 3 || slept[2] != 30*time.Second {
		t.Fatalf("delays %v", slept)
	}
	p.Stop()
}

func TestARefusalIsNotRetried(t *testing.T) {
	for _, k := range []FailureKind{FailInvalid, FailNewerSchema} {
		rec := &fakeRecorder{fails: -1, kind: k}
		var slept []time.Duration
		p := newPipe(rec, &fakeClock{t: at("2026-10-29", 9, 0)}, &slept)
		p.Submit(Simple(KindWake))
		p.Drain()
		if len(rec.calls) != 1 || len(slept) != 0 {
			t.Fatalf("kind %d: calls=%d slept=%v", k, len(rec.calls), slept)
		}
		p.Stop()
	}
}

func TestRetryDelayRepeatsTheLastOne(t *testing.T) {
	r := StandardRetry
	for att, want := range map[int]time.Duration{1: 2 * time.Second, 2: 10 * time.Second, 3: 30 * time.Second, 4: 30 * time.Second, 9: 30 * time.Second} {
		if got := r.delay(att); got != want {
			t.Fatalf("attempt %d: %v", att, got)
		}
	}
}

func TestPausedDropsEventsAndPausingClosesTheOpenSpanNow(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	rec := &fakeRecorder{}
	var slept []time.Duration
	p := newPipe(rec, clk, &slept)
	p.Submit(Sample(0, true))
	clk.Advance(2 * time.Minute)
	p.SetPaused(clk.Now().Add(10 * time.Minute))
	if p.PausedUntil().IsZero() || !p.IsPaused(clk.Now()) {
		t.Fatal("should be paused")
	}
	clk.Advance(time.Minute)
	p.Submit(Sample(0, true))  // dropped
	p.Submit(Simple(KindWake)) // dropped
	p.Drain()
	if len(rec.okays) != 2 || rec.okays[1].ev.Kind != KindStop || !rec.okays[1].at.Equal(at("2026-10-29", 9, 2)) {
		t.Fatalf("calls: %+v", rec.okays)
	}
	clk.Advance(20 * time.Minute) // pause over
	if !p.PausedUntil().IsZero() {
		t.Fatal("pause should have ended")
	}
	p.Submit(Sample(0, true))
	p.Drain()
	if len(rec.okays) != 3 {
		t.Fatalf("resumed event missing: %d", len(rec.okays))
	}
	// A second pause while paused does not queue another stop; a stop is never dropped.
	p.SetPaused(clk.Now().Add(time.Hour))
	p.Drain()
	n := len(rec.calls)
	p.SetPaused(clk.Now().Add(2 * time.Hour))
	p.Submit(Simple(KindStop))
	p.Drain()
	if len(rec.calls) != n+1 {
		t.Fatalf("expected exactly the explicit stop, got %d new", len(rec.calls)-n)
	}
	p.SetPaused(time.Time{})
	if !p.PausedUntil().IsZero() {
		t.Fatal("resume")
	}
	p.Stop()
}

func TestStopClosesAtTheMomentAndWaitsForTheQueue(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	rec := &fakeRecorder{}
	var slept []time.Duration
	p := newPipe(rec, clk, &slept)
	p.Submit(Sample(0, true))
	clk.Advance(time.Minute)
	p.Stop()
	if len(rec.okays) != 2 || rec.okays[1].ev.Kind != KindStop || !rec.okays[1].at.Equal(at("2026-10-29", 9, 1)) {
		t.Fatalf("%+v", rec.okays)
	}
	p.Submit(Sample(0, true)) // after stop: ignored, no panic
	p.Drain()
}

type fakeSource struct {
	started, stopped bool
	deliver          func(Event)
}

func (s *fakeSource) Start(d func(Event)) { s.started = true; s.deliver = d }
func (s *fakeSource) Stop()               { s.stopped = true }

func TestStartRoutesSourceEventsAndStopStopsTheSource(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	rec := &fakeRecorder{}
	var slept []time.Duration
	p := newPipe(rec, clk, &slept)
	src := &fakeSource{}
	p.Start(src)
	src.deliver(Simple(KindWake))
	p.Stop()
	if !src.started || !src.stopped || len(rec.okays) != 2 {
		t.Fatalf("started=%v stopped=%v okays=%d", src.started, src.stopped, len(rec.okays))
	}
}

func TestSamplingIntervals(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	b := func(v bool) *bool { return &v }
	cases := []struct {
		idle *float64
		unl  *bool
		want time.Duration
	}{
		{f(0), b(true), 30 * time.Second}, {f(299), b(true), 30 * time.Second}, {f(300), b(true), 60 * time.Second},
		{f(0), b(false), 60 * time.Second}, {nil, nil, 30 * time.Second}, {nil, b(false), 60 * time.Second},
	}
	for i, c := range cases {
		if got := SamplingInterval(c.idle, c.unl, StandardRules); got != c.want {
			t.Fatalf("case %d: %v", i, got)
		}
	}
}

type fakeReader struct {
	mu   sync.Mutex
	idle []float64
	i    int
}

func (r *fakeReader) Read() (float64, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := r.idle[r.i%len(r.idle)]
	r.i++
	return v, true, nil
}

func TestSamplerSamplesEvery30sWhileActiveAnd60sOnceIdle(t *testing.T) {
	var waits []float64
	var got []Event
	done := make(chan struct{})
	s := &Sampler{Reader: &fakeReader{idle: []float64{0, 100, 300, 400}}, Rules: StandardRules,
		Wait: func(d float64, stop <-chan struct{}) bool {
			waits = append(waits, d)
			if len(waits) == 4 {
				close(done)
				<-stop
				return false
			}
			return true
		}}
	s.Start(func(e Event) { got = append(got, e) })
	<-done
	s.Stop()
	want := []float64{30, 30, 60, 60}
	for i, w := range want {
		if waits[i] != w {
			t.Fatalf("waits %v", waits)
		}
	}
	if len(got) != 4 || got[2].Idle != 300 {
		t.Fatalf("samples %+v", got)
	}
}

func tmp(t *testing.T) string { return t.TempDir() }

func TestStateFileRoundTripAndGuards(t *testing.T) {
	sf := NewStateFile(filepath.Join(tmp(t), "state"))
	if sf.Load().Kind != LoadNone {
		t.Fatal("none expected")
	}
	r := newRun(t)
	r.active(at("2026-10-29", 9, 0), at("2026-10-29", 9, 10))
	if err := sf.Save(r.m); err != nil {
		t.Fatal(err)
	}
	l := sf.Load()
	if l.Kind != LoadMachine || !l.Machine.Equal(r.m) {
		t.Fatalf("load: %+v", l)
	}
	b, _ := os.ReadFile(sf.Path)
	if !strings.HasPrefix(string(b), `{"machine":{`) || !strings.HasSuffix(string(b), "}\n") || !strings.Contains(string(b), `"v":1`) {
		t.Fatalf("shape %s", b)
	}
	os.WriteFile(sf.Path, []byte(`{"v":2,"machine":{}}`), 0o600)
	if sf.Load().Kind != LoadUnreadable {
		t.Fatal("wrong version must be unreadable")
	}
	os.WriteFile(sf.Path, []byte("not json"), 0o600)
	if sf.Load().Kind != LoadUnreadable {
		t.Fatal("garbage must be unreadable")
	}
	os.WriteFile(sf.Path, []byte(strings.Repeat(" ", StateSizeLimit+1)), 0o600)
	if sf.Load().Kind != LoadUnreadable {
		t.Fatal("oversize must be unreadable")
	}
	entries, _ := os.ReadDir(filepath.Dir(sf.Path))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temp file left: %s", e.Name())
		}
	}
}

// failingWriter wraps a writer and fails the first n writes.
type failingWriter struct {
	inner Writer
	fails int
}

func (w *failingWriter) WritePresence(o []Output, now time.Time) (Write, *StoreFailure) {
	if w.fails > 0 {
		w.fails--
		return Write{}, &StoreFailure{FailBusy, errors.New("busy")}
	}
	return w.inner.WritePresence(o, now)
}

func spoolLines(t *testing.T, dir, day string) []string {
	b, err := os.ReadFile(filepath.Join(dir, "presence-"+day+".ndjson"))
	if err != nil {
		return nil
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func TestEngineSavesAfterEveryEventAndACrashResumesTheOpenSpan(t *testing.T) {
	root := tmp(t)
	cal := StandardCalendar(kol)
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	sf := NewStateFile(filepath.Join(root, "state"))
	w := &SpoolWriter{Dir: filepath.Join(root, "spool"), Cal: cal}
	e := NewEngine(w, cal, clk, StandardRules, nil, &sf)
	p := NewPipeline(e, clk, StandardRetry, func(time.Duration) {}, nil)
	for i := 0; i < 5; i++ { // 09:00 .. 09:02
		p.Submit(Sample(0, true))
		p.Drain()
		l := sf.Load()
		if l.Kind != LoadMachine || !l.Machine.IsOpen() || !l.Machine.Equal(e.Machine()) {
			t.Fatalf("state not saved after event %d: %+v", i, l)
		}
		clk.Advance(30 * time.Second)
	}
	// Crash: no Stop. A new process restores the saved machine 40 minutes later.
	clk.Set(at("2026-10-29", 9, 40))
	l := sf.Load()
	if l.Kind != LoadMachine {
		t.Fatal("no saved state")
	}
	e2 := NewEngine(w, cal, clk, StandardRules, &l.Machine, &sf)
	p2 := NewPipeline(e2, clk, StandardRetry, func(time.Duration) {}, nil)
	p2.Submit(Sample(0, true))
	p2.Drain()
	lines := spoolLines(t, w.Dir, "2026-10-29")
	// day.started, then the span 09:00 to last input 09:02 closed from the saved state.
	if len(lines) != 2 || !strings.Contains(lines[0], `"day.started"`) || !strings.Contains(lines[1], `"start":"2026-10-29T09:00:00+05:30"`) ||
		!strings.Contains(lines[1], `"end":"2026-10-29T09:02:00+05:30"`) {
		t.Fatalf("spool: %q", lines)
	}
	if !e2.Machine().IsOpen() {
		t.Fatal("new span should be open from the 09:40 input")
	}
	p.Stop()
	p2.Stop()
}

func TestAFailedWriteLeavesTheMachineAndStateAsTheyWereAndTheRetryWritesOnce(t *testing.T) {
	root := tmp(t)
	cal := StandardCalendar(kol)
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	sf := NewStateFile(filepath.Join(root, "state"))
	inner := &SpoolWriter{Dir: filepath.Join(root, "spool"), Cal: cal}
	fw := &failingWriter{inner: inner, fails: 0}
	e := NewEngine(fw, cal, clk, StandardRules, nil, &sf)
	p := NewPipeline(e, clk, StandardRetry, func(time.Duration) { clk.Advance(5 * time.Minute) }, nil)
	p.Submit(Sample(0, true))
	p.Drain()
	before := e.Machine()
	savedBefore, _ := os.ReadFile(sf.Path)
	clk.Advance(time.Minute)
	fw.fails = 1
	p.Submit(Simple(KindLock)) // closes the span at 09:01; first try fails, retry waits "5 min" of fake time
	p.Drain()
	lines := spoolLines(t, inner.Dir, "2026-10-29")
	if len(lines) != 2 || !strings.Contains(lines[1], `"end":"2026-10-29T09:01:00+05:30"`) {
		t.Fatalf("span must keep the event's own time, got %q", lines)
	}
	if e.Machine().Equal(before) {
		t.Fatal("machine should have advanced after the successful retry")
	}
	if now, _ := os.ReadFile(sf.Path); string(now) == string(savedBefore) {
		t.Fatal("state should be saved after the successful retry")
	}
	p.Stop()
}

func TestSpoolWriterRulesReplayCutsAndClock(t *testing.T) {
	root := tmp(t)
	cal := StandardCalendar(kol)
	w := &SpoolWriter{Dir: root, Cal: cal}
	now := at("2026-10-30", 12, 0)
	s := span(at("2026-10-30", 3, 0, 0), at("2026-10-30", 5, 0), SourceInput)
	wr, f := w.WritePresence([]Output{s}, now)
	if f != nil || wr.Spans != 2 {
		t.Fatalf("cut at the boundary: %+v %v", wr, f)
	}
	if got := spoolLines(t, root, "2026-10-29"); len(got) != 1 || !strings.Contains(got[0], `"end":"2026-10-30T04:00:00+05:30"`) {
		t.Fatalf("%q", got)
	}
	// A replay writes nothing twice.
	if wr, _ := w.WritePresence([]Output{s}, now); wr.Spans != 0 {
		t.Fatalf("replay wrote %d", wr.Spans)
	}
	// A partly covered span writes only the gap.
	if wr, _ := w.WritePresence([]Output{span(at("2026-10-30", 4, 30), at("2026-10-30", 5, 30))}, now); wr.Spans != 1 {
		t.Fatalf("gap: %d", wr.Spans)
	}
	// Never past the clock, never on a later day.
	if wr, _ := w.WritePresence([]Output{span(at("2026-10-30", 11, 0), at("2026-10-30", 13, 0))}, now); wr.Spans != 1 {
		t.Fatalf("clamp: %d", wr.Spans)
	}
	if got := spoolLines(t, root, "2026-10-30"); !strings.Contains(got[len(got)-1], `"end":"2026-10-30T12:00:00+05:30"`) {
		t.Fatalf("%q", got)
	}
	if wr, _ := w.WritePresence([]Output{span(at("2026-10-31", 9, 0), at("2026-10-31", 10, 0))}, now); wr.Spans != 0 {
		t.Fatal("future day written")
	}
	// day.started: once, not when the day already has activity, not in the future.
	if wr, _ := w.WritePresence([]Output{started("2026-10-30", at("2026-10-30", 4, 0))}, now); wr.DayStarts != 0 {
		t.Fatal("day already has activity")
	}
	if wr, _ := w.WritePresence([]Output{started("2026-10-28", at("2026-10-28", 9, 0))}, now); wr.DayStarts != 1 {
		t.Fatal("first start")
	}
	if wr, _ := w.WritePresence([]Output{started("2026-10-28", at("2026-10-28", 9, 0))}, now); wr.DayStarts != 0 {
		t.Fatal("start twice")
	}
	if wr, _ := w.WritePresence([]Output{started("2026-10-31", at("2026-10-30", 11, 0))}, now); wr.DayStarts != 0 {
		t.Fatal("future day start")
	}
}

func TestSpoolHoldsOnlyCountsAndTimestamps(t *testing.T) {
	root := tmp(t)
	w := &SpoolWriter{Dir: root, Cal: StandardCalendar(kol)}
	w.WritePresence([]Output{span(at("2026-10-29", 9, 0), at("2026-10-29", 9, 5))}, at("2026-10-29", 10, 0))
	b, _ := os.ReadFile(filepath.Join(root, "presence-2026-10-29.ndjson"))
	for _, k := range []string{"title", "app", "key", "url"} {
		if strings.Contains(string(b), `"`+k) {
			t.Fatalf("unexpected field %s in %s", k, b)
		}
	}
}

func TestControlFilePausesAndResumesThePipeline(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	rec := &fakeRecorder{}
	var slept []time.Duration
	p := newPipe(rec, clk, &slept)
	c := NewControl(filepath.Join(tmp(t), "jobs"))
	var last time.Time
	c.Apply(p, &last) // no file: nothing
	p.Submit(Sample(0, true))
	if err := c.WritePause(clk.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	clk.Advance(time.Minute)
	c.Apply(p, &last)
	if p.PausedUntil().IsZero() {
		t.Fatal("not paused")
	}
	p.Submit(Sample(0, true)) // dropped
	p.Drain()
	if len(rec.okays) != 2 || rec.okays[1].ev.Kind != KindStop {
		t.Fatalf("%+v", rec.okays)
	}
	c.WriteResume()
	c.Apply(p, &last)
	if !p.PausedUntil().IsZero() {
		t.Fatal("still paused")
	}
	os.WriteFile(c.Path, []byte("garbage"), 0o600)
	c.Apply(p, &last) // unreadable counts as none
	p.Stop()
}
