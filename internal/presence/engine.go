package presence

import (
	"bytes"
	"io"
	"sync"
	"time"

	"github.com/lakshanir8/applog-win/applog"
)

func bytesReader(b []byte) io.Reader { return bytes.NewReader(b) }

// Clock is injected so tests control time.
type Clock interface{ Now() time.Time }

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now() }

// FailureKind says whether a store failure may come back.
type FailureKind int

const (
	FailBusy FailureKind = iota
	FailIO
	FailFull
	FailInvalid     // refused by validation: will not succeed on retry
	FailNewerSchema // written by a newer version: will not succeed on retry
)

type StoreFailure struct {
	Kind FailureKind
	Err  error
}

func (f *StoreFailure) Error() string { return f.Err.Error() }

// Write is what one event wrote.
type Write struct{ Spans, DayStarts int }

// Recording is where presence events end up: the engine, or a fake in tests.
// instant is when the event happened. A retry passes the same one.
type Recording interface {
	RecordPresence(ev Event, at time.Time) (Write, *StoreFailure)
}

// Writer persists the outputs the machine asks for.
type Writer interface {
	WritePresence(outputs []Output, now time.Time) (Write, *StoreFailure)
}

// Engine is the pure Machine with a Writer behind it and a state file beside it. A write that fails leaves the
// machine as it was, so the event can be handed over again. The machine is saved after every event.
type Engine struct {
	mu      sync.Mutex
	machine Machine
	writer  Writer
	cal     Calendar
	clock   Clock
	state   *StateFile
	// OnSaveError is called when the state file cannot be written; the event itself has been recorded.
	OnSaveError func(error)
	// Log receives one fixed-vocabulary record per event, the Mac AppLog counterpart. Nil logs nothing.
	Log applog.Sink
}

func NewEngine(w Writer, cal Calendar, clock Clock, rules Rules, restoring *Machine, state *StateFile) *Engine {
	e := &Engine{writer: w, cal: cal, clock: clock, state: state}
	if restoring != nil {
		e.machine = *restoring
	} else {
		e.machine = NewMachine(rules)
	}
	return e
}

func (e *Engine) Machine() Machine {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.machine
}

// RecordPresence implements Recording. One record per event, as the Mac AppWriter records it: a sample or an
// event with its outcome and millis, and a save failure of the state file as presence.save.
func (e *Engine) RecordPresence(ev Event, at time.Time) (Write, *StoreFailure) {
	e.mu.Lock()
	defer e.mu.Unlock()
	watch := applog.NewStopwatch()
	op := applog.OpPresenceEvent
	if ev.Kind == KindSample {
		op = applog.OpPresenceSample
	}
	next := e.machine
	outputs := next.Handle(ev, at, e.cal)
	written, fail := e.writer.WritePresence(outputs, e.clock.Now())
	if fail != nil {
		logPresence(e.Log, op, applog.Failed(logCode(fail.Kind)), watch.Millis())
		return Write{}, fail
	}
	e.machine = next
	if e.state != nil {
		if err := e.state.Save(next); err != nil {
			logPresence(e.Log, applog.OpPresenceSave, applog.Failed(applog.CodeOther), 0)
			if e.OnSaveError != nil {
				e.OnSaveError(err)
			}
		}
	}
	logPresence(e.Log, op, applog.OK(), watch.Millis())
	return written, nil
}
