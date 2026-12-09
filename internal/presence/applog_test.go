package presence

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lakshanir8/applog-win/applog"
)

// refusingRecorder fails every event with the given failure, except a stop.
type refusingRecorder struct{ kind FailureKind }

func (r *refusingRecorder) RecordPresence(ev Event, at time.Time) (Write, *StoreFailure) {
	if ev.Kind == KindStop {
		return Write{}, nil
	}
	return Write{}, &StoreFailure{r.kind, errRefused}
}

var errRefused = errors.New("refused")

// captureSink is the AppLog fake: it keeps every record.
type captureSink struct {
	mu      sync.Mutex
	records []applog.Record
}

func (s *captureSink) Log(r applog.Record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.records = append(s.records, r)
}

func (s *captureSink) messages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, r := range s.records {
		out = append(out, string(r.Category)+" "+r.Message())
	}
	return out
}

// A sample and an event each leave one record, as the Mac AppWriter logs them.
func TestEngineLogsEachEvent(t *testing.T) {
	root := tmp(t)
	cal := StandardCalendar(kol)
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	sink := &captureSink{}
	e := NewEngine(&SpoolWriter{Dir: root + "/spool", Cal: cal}, cal, clk, StandardRules, nil, nil)
	e.Log = sink
	if _, fail := e.RecordPresence(Sample(0, true), clk.Now()); fail != nil {
		t.Fatal(fail)
	}
	clk.Advance(30 * time.Second)
	if _, fail := e.RecordPresence(Simple(KindLock), clk.Now()); fail != nil {
		t.Fatal(fail)
	}
	got := sink.messages()
	if len(got) != 2 ||
		!strings.HasPrefix(got[0], "presence presence.sample ok ") ||
		!strings.HasPrefix(got[1], "presence presence.event ok ") {
		t.Fatalf("records: %q", got)
	}
}

// A failed write logs the event with the failure's code word, never the failure's text.
func TestEngineLogsAFailedWrite(t *testing.T) {
	root := tmp(t)
	cal := StandardCalendar(kol)
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	sink := &captureSink{}
	fw := &failingWriter{inner: &SpoolWriter{Dir: root + "/spool", Cal: cal}, fails: 1}
	e := NewEngine(fw, cal, clk, StandardRules, nil, nil)
	e.Log = sink
	if _, fail := e.RecordPresence(Sample(0, true), clk.Now()); fail == nil {
		t.Fatal("expected a failure")
	}
	got := sink.messages()
	if len(got) != 1 || !strings.HasPrefix(got[0], "presence presence.sample failed code=busy ") {
		t.Fatalf("records: %q", got)
	}
}

// Each retry and the give-up leave a presence.deliver record, as the Mac PresencePipeline logs them.
func TestPipelineLogsRetriesAndGiveUp(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	sink := &captureSink{}
	rec := &refusingRecorder{kind: FailBusy}
	p := NewPipeline(rec, clk, Retry{MaxAttempts: 3, Delays: []time.Duration{time.Second}}, func(time.Duration) {}, nil)
	p.Log = sink
	p.Submit(Sample(0, true))
	p.Drain()
	p.Stop()
	got := sink.messages()
	want := []string{
		"presence presence.deliver retry code=busy attempt=1",
		"presence presence.deliver retry code=busy attempt=2",
		"presence presence.deliver gave up code=busy attempt=3",
	}
	if len(got) != len(want) {
		t.Fatalf("records: %q", got)
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w) {
			t.Fatalf("record %d: %q, want prefix %q", i, got[i], w)
		}
	}
}

// A refusal that cannot come back gives up at once, with no retry record.
func TestPipelineLogsGiveUpWithoutRetryOnARefusal(t *testing.T) {
	clk := &fakeClock{t: at("2026-10-29", 9, 0)}
	sink := &captureSink{}
	rec := &refusingRecorder{kind: FailNewerSchema}
	p := NewPipeline(rec, clk, StandardRetry, func(time.Duration) {}, nil)
	p.Log = sink
	p.Submit(Sample(0, true))
	p.Drain()
	p.Stop()
	got := sink.messages()
	if len(got) != 1 || !strings.HasPrefix(got[0], "presence presence.deliver gave up code=newer_schema attempt=1") {
		t.Fatalf("records: %q", got)
	}
}
