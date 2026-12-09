package presence

import (
	"fmt"
	"sync"
	"time"

	"github.com/lakshanir8/applog-win/applog"
)

// Retry is how an event the store would not take is tried again (SPEC 8.4).
type Retry struct {
	MaxAttempts int             // tries in all, the first included
	Delays      []time.Duration // wait before the second try, the third and so on. The last one repeats.
}

var StandardRetry = Retry{MaxAttempts: 4, Delays: []time.Duration{2 * time.Second, 10 * time.Second, 30 * time.Second}}

// retries: a busy, unreadable or full store may come back. A refusal by validation or a newer schema will not.
func (r Retry) retries(k FailureKind) bool { return k != FailInvalid && k != FailNewerSchema }

func (r Retry) delay(afterAttempt int) time.Duration {
	if len(r.Delays) == 0 {
		return 0
	}
	i := afterAttempt - 1
	if i < 0 {
		i = 0
	}
	if i > len(r.Delays)-1 {
		i = len(r.Delays) - 1
	}
	return r.Delays[i]
}

// Sampling: every 30 s while input is recent enough for a span to be open, every 60 s once the machine has been idle
// for the close threshold or is locked.
const (
	ActiveInterval = 30 * time.Second
	IdleInterval   = 60 * time.Second
)

// SamplingInterval takes nil for an unknown idle time or lock state.
func SamplingInterval(idleSeconds *float64, unlocked *bool, rules Rules) time.Duration {
	if unlocked != nil && !*unlocked {
		return IdleInterval
	}
	if idleSeconds == nil {
		return ActiveInterval
	}
	if *idleSeconds < rules.CloseIdle {
		return ActiveInterval
	}
	return IdleInterval
}

// EventSource feeds events to the pipeline.
type EventSource interface {
	Start(deliver func(Event))
	Stop()
}

// Logger gets one line per delivery problem. It never carries content.
type Logger func(format string, args ...any)

type item struct {
	ev      Event
	at      time.Time
	barrier chan struct{}
}

// Pipeline moves events from the machine to the writer, in order, each at the time it happened.
//
// Sources call Submit from any goroutine. It reads the clock and queues the event under one lock, so the order of the
// queue is the order of the times. One consumer takes them one at a time: it hands each to the recorder with its own
// time, and a failed write is tried again with that same time while the events behind it wait. A retry therefore
// cannot move an event to the time of the retry, and two events cannot pass each other.
//
// Capture paused (SPEC 5.2): while paused, events are dropped, and pausing closes the open span at that moment.
type Pipeline struct {
	clock  Clock
	retry  Retry
	sleep  func(time.Duration)
	log    Logger
	rec    Recording
	mu     sync.Mutex
	cond   *sync.Cond
	q      []item
	closed bool
	paused time.Time
	source EventSource
	done   chan struct{}
	// Log receives a presence.deliver record for each retry and each give-up, the Mac PresencePipeline
	// counterpart. Nil logs nothing.
	Log applog.Sink
}

func NewPipeline(rec Recording, clock Clock, retry Retry, sleep func(time.Duration), log Logger) *Pipeline {
	if sleep == nil {
		sleep = time.Sleep
	}
	if log == nil {
		log = func(string, ...any) {}
	}
	p := &Pipeline{clock: clock, retry: retry, sleep: sleep, log: log, rec: rec, done: make(chan struct{})}
	p.cond = sync.NewCond(&p.mu)
	go p.consume()
	return p
}

func (p *Pipeline) consume() {
	defer close(p.done)
	for {
		p.mu.Lock()
		for len(p.q) == 0 && !p.closed {
			p.cond.Wait()
		}
		if len(p.q) == 0 {
			p.mu.Unlock()
			return
		}
		it := p.q[0]
		p.q = p.q[1:]
		p.mu.Unlock()
		if it.barrier != nil {
			close(it.barrier)
			continue
		}
		p.deliver(it.ev, it.at)
	}
}

func (p *Pipeline) deliver(ev Event, at time.Time) {
	attempt := 1
	watch := applog.NewStopwatch()
	for {
		_, fail := p.rec.RecordPresence(ev, at)
		if fail == nil {
			return
		}
		if attempt >= p.retry.MaxAttempts || !p.retry.retries(fail.Kind) {
			p.log("presence deliver gave up: event=%s kind=%d attempt=%d", ev.Kind, fail.Kind, attempt)
			logPresence(p.Log, applog.OpPresenceDeliver, applog.GaveUp(logCode(fail.Kind), attempt), watch.Millis())
			return
		}
		p.log("presence deliver retry: event=%s kind=%d attempt=%d", ev.Kind, fail.Kind, attempt)
		logPresence(p.Log, applog.OpPresenceDeliver, applog.Retry(logCode(fail.Kind), attempt), watch.Millis())
		p.sleep(p.retry.delay(attempt))
		attempt++
	}
}

// Start starts the source. Its events go to Submit.
func (p *Pipeline) Start(src EventSource) {
	p.mu.Lock()
	p.source = src
	p.mu.Unlock()
	src.Start(p.Submit)
}

func (p *Pipeline) enqueueLocked(it item) bool {
	if p.closed {
		return false
	}
	p.q = append(p.q, it)
	p.cond.Signal()
	return true
}

// Submit queues one event at the time the clock reads now. Dropped while capture is paused, except a stop.
func (p *Pipeline) Submit(ev Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.clock.Now()
	if ev.Kind != KindStop && !p.paused.IsZero() {
		if now.Before(p.paused) {
			return
		}
		p.paused = time.Time{}
	}
	p.enqueueLocked(item{ev: ev, at: now})
}

// Drain returns once every event queued before the call has been handled, or given up on.
func (p *Pipeline) Drain() {
	b := make(chan struct{})
	p.mu.Lock()
	ok := p.enqueueLocked(item{barrier: b})
	p.mu.Unlock()
	if ok {
		<-b
	}
}

// Stop stops the source, closes the open span at this moment and waits for the queue to empty.
func (p *Pipeline) Stop() {
	p.mu.Lock()
	src := p.source
	p.source = nil
	p.mu.Unlock()
	if src != nil {
		src.Stop()
	}
	p.Submit(Simple(KindStop))
	p.Drain()
	p.mu.Lock()
	already := p.closed
	p.closed = true
	p.cond.Broadcast()
	p.mu.Unlock()
	if !already {
		<-p.done
	}
}

// StopAndWait is Stop for a place that cannot wait long. It gives up after timeout: the next launch closes the span
// at its last input from the saved state. It reports whether Stop finished.
func (p *Pipeline) StopAndWait(timeout time.Duration) bool {
	done := make(chan struct{})
	go func() { p.Stop(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}

// SetPaused pauses capture until until, or resumes with the zero time or a time that has passed. Pausing closes the
// open span now. Use a far-future time for "until resumed".
func (p *Pipeline) SetPaused(until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.clock.Now()
	if until.IsZero() || !until.After(now) {
		p.paused = time.Time{}
		return
	}
	if p.paused.IsZero() || !now.Before(p.paused) {
		p.enqueueLocked(item{ev: Simple(KindStop), at: now})
	}
	p.paused = until
}

// PausedUntil is when the pause ends, or the zero time when capture is not paused.
func (p *Pipeline) PausedUntil() time.Time {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.paused.IsZero() && p.clock.Now().Before(p.paused) {
		return p.paused
	}
	return time.Time{}
}

func (p *Pipeline) IsPaused(at time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.paused.IsZero() && at.Before(p.paused)
}

func (k FailureKind) String() string {
	return fmt.Sprintf("failure(%d)", int(k))
}
