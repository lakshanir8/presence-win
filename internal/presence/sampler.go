package presence

import "sync"

// IdleReader reads the two things the sampler needs and nothing else (SPEC 13: idle seconds only).
type IdleReader interface {
	// Read returns seconds since the last keyboard or pointer input of any kind, and whether the session is
	// unlocked and on the active desktop.
	Read() (idleSeconds float64, unlocked bool, err error)
}

// Sampler is the idle sampler: one sample every 30 s while input is recent, every 60 s once idle or locked.
// Wait is injected: it blocks for the duration or returns false when stop is closed.
type Sampler struct {
	Reader IdleReader
	Rules  Rules
	Wait   func(d float64, stop <-chan struct{}) bool

	mu   sync.Mutex
	stop chan struct{}
	done chan struct{}
}

func (s *Sampler) Start(deliver func(Event)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stop = make(chan struct{})
	s.done = make(chan struct{})
	stop, done := s.stop, s.done
	go func() {
		defer close(done)
		for {
			interval := ActiveInterval
			idle, unlocked, err := s.Reader.Read()
			if err == nil {
				deliver(Sample(idle, unlocked))
				interval = SamplingInterval(&idle, &unlocked, s.Rules)
			}
			if !s.Wait(interval.Seconds(), stop) {
				return
			}
		}
	}()
}

func (s *Sampler) Stop() {
	s.mu.Lock()
	stop, done := s.stop, s.done
	s.stop = nil
	s.mu.Unlock()
	if stop != nil {
		close(stop)
		<-done
	}
}

// Multi runs several sources as one.
type Multi []EventSource

func (m Multi) Start(deliver func(Event)) {
	for _, s := range m {
		s.Start(deliver)
	}
}
func (m Multi) Stop() {
	for _, s := range m {
		s.Stop()
	}
}
