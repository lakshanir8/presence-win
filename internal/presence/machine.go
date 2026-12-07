// Package presence is a Go port of Cadence's presence engine (SPEC 8.4): the state machine,
// the event pipeline (PresencePipeline.swift) and the state file (PresenceStateFile.swift).
// Presence is counts and timestamps only (SPEC 13): never keys, app names or window titles.
package presence

import (
	"encoding/json"
	"fmt"
	"math"
	"time"
)

type Source string

const (
	SourceInput  Source = "input"
	SourceWake   Source = "wake"
	SourceUnlock Source = "unlock"
)

type Kind int

const (
	KindSample Kind = iota
	KindWake
	KindSleep
	KindLock
	KindUnlock
	KindSessionActive
	KindSessionResigned
	KindPowerOff
	KindStop
)

func (k Kind) String() string {
	return [...]string{"sample", "wake", "sleep", "lock", "unlock", "sessionActive", "sessionResigned", "powerOff", "stop"}[k]
}

// Event is what the OS tells the engine. Each event happens at the instant the clock reads when handed over.
type Event struct {
	Kind     Kind
	Idle     float64 // KindSample only: seconds since the last keyboard or pointer input
	Unlocked bool    // KindSample only
}

func Sample(idle float64, unlocked bool) Event {
	return Event{Kind: KindSample, Idle: idle, Unlocked: unlocked}
}
func Simple(k Kind) Event { return Event{Kind: k} }

type Rules struct {
	ActiveIdle float64 `json:"activeIdle"`
	CloseIdle  float64 `json:"closeIdle"`
}

var StandardRules = Rules{ActiveIdle: 5, CloseIdle: 300}

type Day struct {
	Day   string // YYYY-MM-DD
	Zone  string // IANA name
	Start time.Time
}

// Calendar places an instant on a workday.
type Calendar interface {
	Workday(instant time.Time) Day
	// DayStart is where the workday with the given date starts.
	DayStart(day string) time.Time
}

type OutputKind int

const (
	OutSpan OutputKind = iota
	OutDayStarted
)

// Output is what the machine asks to be written.
type Output struct {
	Kind       OutputKind
	Start, End time.Time // span
	Source     Source    // span
	Day, Zone  string    // dayStarted
	At         time.Time // dayStarted
}

// Machine is the pure presence state machine. Copying it by value is a snapshot.
type Machine struct {
	Rules      Rules
	open       time.Time
	openSource Source
	lastInput  time.Time
	lastTime   time.Time
	locked     bool
	asleep     bool
	pending    Source
	startedDay string
}

func NewMachine(r Rules) Machine { return Machine{Rules: r, pending: SourceInput} }

func (m Machine) IsOpen() bool { return !m.open.IsZero() }

func first(ts ...time.Time) time.Time {
	for _, t := range ts {
		if !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}

func secs(s float64) time.Duration { return time.Duration(s * float64(time.Second)) }

func (m *Machine) Handle(ev Event, t time.Time, cal Calendar) []Output {
	var out []Output
	if !m.lastTime.IsZero() && (t.Before(m.lastTime) || t.Sub(m.lastTime).Seconds() > m.Rules.CloseIdle) {
		out = append(out, m.close(first(m.lastInput, m.open, m.lastTime))...)
	}
	m.lastTime = t

	switch ev.Kind {
	case KindSample:
		out = append(out, m.sample(ev.Idle, ev.Unlocked, t, cal)...)
	case KindSleep, KindPowerOff:
		out = append(out, m.closeForEvent(t, cal)...)
		m.asleep = true
	case KindLock, KindSessionResigned:
		out = append(out, m.closeForEvent(t, cal)...)
		m.locked = true
	case KindWake:
		if m.asleep || m.open.IsZero() {
			m.asleep = false
			m.pending = SourceWake
		}
	case KindUnlock, KindSessionActive:
		if m.locked {
			m.locked = false
			m.pending = SourceUnlock
		}
	case KindStop:
		out = append(out, m.closeForEvent(t, cal)...)
	}
	return out
}

func (m *Machine) sample(idle float64, unlocked bool, t time.Time, cal Calendar) []Output {
	var out []Output
	if math.IsNaN(idle) || math.IsInf(idle, 0) || idle < 0 {
		return nil
	}
	if m.asleep {
		// Samples are only taken while the machine is awake, so a wake was missed.
		m.asleep = false
		m.pending = SourceWake
	}
	if !unlocked {
		if !m.locked {
			out = append(out, m.closeForEvent(t, cal)...)
			m.locked = true
		}
		return out
	}
	if m.locked {
		m.locked = false
		m.pending = SourceUnlock
	}
	input := t.Add(-secs(idle))
	if !m.open.IsZero() {
		li := m.lastInput
		if li.IsZero() {
			li = input.Add(-time.Second)
		}
		if input.After(li) {
			out = append(out, m.rollOver(input, cal)...)
			m.lastInput = input
		}
	}
	if !m.open.IsZero() && idle >= m.Rules.CloseIdle {
		return append(out, m.close(input)...)
	}
	if idle >= m.Rules.ActiveIdle {
		return out
	}
	if m.open.IsZero() {
		m.open = input
		m.openSource = m.pending
		m.pending = SourceInput
		m.lastInput = input
	}
	return append(out, m.markStarted(cal.Workday(input), input)...)
}

// closeForEvent closes at t, unless the last input was already a close's worth of idle before it. A last
// input on an earlier workday closes at the boundary.
func (m *Machine) closeForEvent(t time.Time, cal Calendar) []Output {
	if m.lastInput.IsZero() {
		return m.close(t)
	}
	if t.Sub(m.lastInput).Seconds() >= m.Rules.CloseIdle {
		return m.close(m.lastInput)
	}
	day := cal.Workday(t)
	if cal.Workday(m.lastInput).Day != day.Day {
		end := t
		if day.Start.Before(end) {
			end = day.Start
		}
		return m.close(end)
	}
	return m.close(t)
}

func (m *Machine) rollOver(input time.Time, cal Calendar) []Output {
	day := cal.Workday(input)
	if m.open.IsZero() || cal.Workday(m.open).Day == day.Day {
		return nil
	}
	start := m.open
	cut := day.Start
	if start.After(cut) {
		cut = start
	}
	if input.Before(cut) {
		cut = input
	}
	m.open = input
	var out []Output
	if cut.After(start) {
		src := m.openSource
		if src == "" {
			src = SourceInput
		}
		out = append(out, Output{Kind: OutSpan, Start: start, End: cut, Source: src})
	}
	return append(out, m.markStarted(day, input)...)
}

func (m *Machine) markStarted(day Day, input time.Time) []Output {
	if m.startedDay == day.Day {
		return nil
	}
	m.startedDay = day.Day
	return []Output{{Kind: OutDayStarted, Day: day.Day, Zone: day.Zone, At: input}}
}

func (m *Machine) close(end time.Time) []Output {
	if m.open.IsZero() {
		return nil
	}
	start := m.open
	src := m.openSource
	if src == "" {
		src = SourceInput
	}
	m.open, m.openSource, m.lastInput = time.Time{}, "", time.Time{}
	if end.After(start) {
		return []Output{{Kind: OutSpan, Start: start, End: end, Source: src}}
	}
	return nil
}

// FixedCalendar is one zone and one day boundary (default 04:00).
type FixedCalendar struct {
	Loc            *time.Location
	BoundaryHour   int
	BoundaryMinute int
}

func StandardCalendar(loc *time.Location) FixedCalendar {
	return FixedCalendar{Loc: loc, BoundaryHour: 4}
}

func (c FixedCalendar) Workday(instant time.Time) Day {
	l := instant.In(c.Loc)
	d := time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, c.Loc)
	if l.Before(time.Date(l.Year(), l.Month(), l.Day(), c.BoundaryHour, c.BoundaryMinute, 0, 0, c.Loc)) {
		d = d.AddDate(0, 0, -1)
	}
	ds := d.Format("2006-01-02")
	return Day{Day: ds, Zone: c.Loc.String(), Start: c.DayStart(ds)}
}

func (c FixedCalendar) DayStart(day string) time.Time {
	d, err := time.ParseInLocation("2006-01-02", day, c.Loc)
	if err != nil {
		return time.Time{}
	}
	return time.Date(d.Year(), d.Month(), d.Day(), c.BoundaryHour, c.BoundaryMinute, 0, 0, c.Loc)
}

// --- persistence format: same shape as the Mac's Codable PresenceMachine (Swift Date = seconds since 2001-01-01 UTC).

const swiftRef = 978307200

func toSwift(t time.Time) *float64 {
	if t.IsZero() {
		return nil
	}
	v := float64(t.UnixNano()-swiftRef*int64(time.Second)) / 1e9
	return &v
}

func fromSwift(v *float64) time.Time {
	if v == nil {
		return time.Time{}
	}
	return time.Unix(0, int64(math.Round((*v+swiftRef)*1e9)))
}

// Keys are in sorted order, like the Mac's .sortedKeys encoder.
type machineJSON struct {
	Asleep     bool     `json:"asleep"`
	LastInput  *float64 `json:"lastInput,omitempty"`
	LastTime   *float64 `json:"lastTime,omitempty"`
	Locked     bool     `json:"locked"`
	Open       *float64 `json:"open,omitempty"`
	OpenSource *Source  `json:"openSource,omitempty"`
	Pending    Source   `json:"pending"`
	Rules      Rules    `json:"rules"`
	StartedDay *string  `json:"startedDay,omitempty"`
}

func (m Machine) MarshalJSON() ([]byte, error) {
	j := machineJSON{Asleep: m.asleep, LastInput: toSwift(m.lastInput), LastTime: toSwift(m.lastTime), Locked: m.locked,
		Open: toSwift(m.open), Pending: m.pending, Rules: m.Rules}
	if m.openSource != "" {
		s := m.openSource
		j.OpenSource = &s
	}
	if m.startedDay != "" {
		s := m.startedDay
		j.StartedDay = &s
	}
	return json.Marshal(j)
}

func (m *Machine) UnmarshalJSON(b []byte) error {
	var j machineJSON
	if err := json.Unmarshal(b, &j); err != nil {
		return err
	}
	switch j.Pending {
	case SourceInput, SourceWake, SourceUnlock:
	default:
		return fmt.Errorf("bad pending source %q", j.Pending)
	}
	*m = Machine{Rules: j.Rules, open: fromSwift(j.Open), lastInput: fromSwift(j.LastInput), lastTime: fromSwift(j.LastTime),
		locked: j.Locked, asleep: j.Asleep, pending: j.Pending}
	if j.OpenSource != nil {
		m.openSource = *j.OpenSource
	}
	if j.StartedDay != nil {
		m.startedDay = *j.StartedDay
	}
	return nil
}

// Equal compares two machines by instant, not by time zone representation.
func (m Machine) Equal(o Machine) bool {
	return m.Rules == o.Rules && m.open.Equal(o.open) && m.openSource == o.openSource && m.lastInput.Equal(o.lastInput) &&
		m.lastTime.Equal(o.lastTime) && m.locked == o.locked && m.asleep == o.asleep && m.pending == o.pending &&
		m.startedDay == o.startedDay
}

// Snapshot is what `status` shows about the machine: times and flags only.
type Snapshot struct {
	Open      bool       `json:"open"`
	OpenSince *time.Time `json:"open_since,omitempty"`
	LastInput *time.Time `json:"last_input,omitempty"`
	Locked    bool       `json:"locked"`
	Asleep    bool       `json:"asleep"`
	Day       string     `json:"started_day,omitempty"`
}

func (m Machine) Snapshot() Snapshot {
	sn := Snapshot{Open: m.IsOpen(), Locked: m.locked, Asleep: m.asleep, Day: m.startedDay}
	if !m.open.IsZero() {
		t := m.open
		sn.OpenSince = &t
	}
	if !m.lastInput.IsZero() {
		t := m.lastInput
		sn.LastInput = &t
	}
	return sn
}
