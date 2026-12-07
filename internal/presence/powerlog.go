package presence

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// SourcePowerlog labels spans backfilled from a power or event log (SPEC 8.4).
const SourcePowerlog Source = "powerlog"

// PowerLogSpan is one stretch of awake time that belongs to a single workday.
type PowerLogSpan struct {
	Day        string
	Start, End time.Time
}

type PowerLogResult struct {
	Spans     []PowerLogSpan // time order, split at the day boundary, none shorter than the minimum
	Malformed int            // lines that start like a dated log line but could not be read
	Events    int            // wake, sleep and display events used
}

// PowerLogDay is the per-day summary for the dry-run table.
type PowerLogDay struct {
	Day         string
	First, Last string // RFC 3339 in the zone given to Summarize
	Spans       int
}

func SummarizePowerLog(spans []PowerLogSpan, loc *time.Location) []PowerLogDay {
	type row struct {
		first, last time.Time
		n           int
	}
	by := map[string]*row{}
	for _, s := range spans {
		if r, ok := by[s.Day]; ok {
			if s.Start.Before(r.first) {
				r.first = s.Start
			}
			if s.End.After(r.last) {
				r.last = s.End
			}
			r.n++
		} else {
			by[s.Day] = &row{s.Start, s.End, 1}
		}
	}
	days := make([]string, 0, len(by))
	for d := range by {
		days = append(days, d)
	}
	sort.Strings(days)
	var out []PowerLogDay
	for _, d := range days {
		r := by[d]
		out = append(out, PowerLogDay{d, r.first.In(loc).Format(tsLayout), r.last.In(loc).Format(tsLayout), r.n})
	}
	return out
}

// PowerLogParser reads the text of `pmset -g log` (or the Windows event log in the same line shape) into awake
// spans. A Wake line or "Display is turned on" starts awake time; a Sleep line or "Display is turned off" ends it.
// DarkWake and every other event type are ignored. Lines carry their own UTC offset, so each one is a real
// instant; the calendar's zone is used only to assign workdays.
type PowerLogParser struct {
	Cal            FixedCalendar
	MinimumSeconds int
}

func NewPowerLogParser(cal FixedCalendar) PowerLogParser {
	return PowerLogParser{Cal: cal, MinimumSeconds: 60}
}

type plEvent struct {
	at    time.Time
	on    bool
	order int
}

type lineKind int

const (
	lineEvent lineKind = iota
	lineIgnored
	lineMalformed
)

// Parse: now bounds the log. Later lines are ignored, and awake time still open at the end is kept only when it
// started on today's workday.
func (p PowerLogParser) Parse(text string, now time.Time) PowerLogResult {
	var events []plEvent
	var res PowerLogResult
	order := 0
	for _, raw := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' }) {
		raw = strings.TrimSuffix(raw, "\r")
		if raw == "" {
			continue
		}
		kind, at, on := parseLine(raw)
		switch kind {
		case lineEvent:
			if at.After(now) {
				continue
			}
			events = append(events, plEvent{at, on, order})
			order++
		case lineMalformed:
			res.Malformed++
		}
	}
	sort.SliceStable(events, func(i, j int) bool {
		if !events[i].at.Equal(events[j].at) {
			return events[i].at.Before(events[j].at)
		}
		return events[i].order < events[j].order
	})
	type pair struct{ a, b time.Time }
	var intervals []pair
	var open time.Time
	for _, e := range events {
		if e.on {
			if open.IsZero() {
				open = e.at
			}
		} else if !open.IsZero() {
			intervals = append(intervals, pair{open, e.at})
			open = time.Time{}
		}
	}
	if !open.IsZero() && p.Cal.Workday(open).Day == p.Cal.Workday(now).Day {
		intervals = append(intervals, pair{open, now})
	}
	for _, iv := range intervals {
		res.Spans = append(res.Spans, p.split(iv.a, iv.b)...)
	}
	res.Events = len(events)
	return res
}

// split cuts an interval at every day boundary it crosses and drops pieces under the minimum.
func (p PowerLogParser) split(start, end time.Time) []PowerLogSpan {
	var out []PowerLogSpan
	cur := start
	for cur.Before(end) {
		d := p.Cal.Workday(cur)
		dayEnd := p.Cal.DayStart(nextDay(d.Day))
		stop := end
		if dayEnd.After(cur) && dayEnd.Before(end) {
			stop = dayEnd
		}
		if int(stop.Sub(cur).Seconds()) >= p.MinimumSeconds {
			out = append(out, PowerLogSpan{d.Day, cur, stop})
		}
		cur = stop
	}
	return out
}

func digits(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

// parseLine reads "YYYY-MM-DD HH:MM:SS +ZZZZ Type<TAB>detail".
func parseLine(raw string) (lineKind, time.Time, bool) {
	// Only lines that begin like a date count as log lines; headers and blanks are ignored quietly.
	if len(raw) < 5 || raw[4] != '-' {
		return lineIgnored, time.Time{}, false
	}
	if _, ok := digits(raw[0:4]); !ok {
		return lineIgnored, time.Time{}, false
	}
	bad := func() (lineKind, time.Time, bool) { return lineMalformed, time.Time{}, false }
	if len(raw) < 26 || raw[7] != '-' || raw[10] != ' ' || raw[13] != ':' || raw[16] != ':' || raw[19] != ' ' ||
		(raw[20] != '+' && raw[20] != '-') || raw[25] != ' ' {
		return bad()
	}
	y, ok1 := digits(raw[0:4])
	mo, ok2 := digits(raw[5:7])
	d, ok3 := digits(raw[8:10])
	h, ok4 := digits(raw[11:13])
	mi, ok5 := digits(raw[14:16])
	s, ok6 := digits(raw[17:19])
	oh, ok7 := digits(raw[21:23])
	om, ok8 := digits(raw[23:25])
	if !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7 && ok8) || h > 23 || mi > 59 || s > 59 || oh > 23 || om > 59 {
		return bad()
	}
	if mo < 1 || mo > 12 || d < 1 || d > 31 || time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC).Day() != d {
		return bad()
	}
	off := oh*3600 + om*60
	if raw[20] == '-' {
		off = -off
	}
	at := time.Date(y, time.Month(mo), d, h, mi, s, 0, time.FixedZone("", off))
	rest := raw[26:]
	typ, detail := strings.TrimSpace(rest), ""
	if i := strings.IndexByte(rest, '\t'); i >= 0 {
		typ, detail = strings.TrimSpace(rest[:i]), rest[i+1:]
	}
	switch typ {
	case "Wake":
		return lineEvent, at, true
	case "Sleep":
		return lineEvent, at, false
	case "DarkWake":
		return lineIgnored, time.Time{}, false
	}
	if strings.HasPrefix(detail, "Display is turned on") {
		return lineEvent, at, true
	}
	if strings.HasPrefix(detail, "Display is turned off") {
		return lineEvent, at, false
	}
	return lineIgnored, time.Time{}, false
}

// BackfillResult counts input spans: written when any part was new, skipped when everything was recorded already.
type BackfillResult struct{ Written, Skipped int }

// Backfill adds power log spans, labelled powerlog. Safe to run again: spans already recorded are skipped, never
// duplicated. A span on a day after today, or ending after now, refuses the whole batch and nothing is written.
func (w *SpoolWriter) Backfill(spans []PowerLogSpan, now time.Time) (BackfillResult, error) {
	var res BackfillResult
	if len(spans) == 0 {
		return res, nil
	}
	today := w.Cal.Workday(now).Day
	for _, s := range spans {
		if s.Day > today {
			return res, fmt.Errorf("span on %s is in the future", s.Day)
		}
		if s.End.After(now) {
			return res, fmt.Errorf("span ending %s is in the future", s.End.Format(tsLayout))
		}
	}
	for _, s := range spans {
		wr, f := w.WritePresence([]Output{{Kind: OutSpan, Start: s.Start, End: s.End, Source: SourcePowerlog}}, now)
		if f != nil {
			return res, f.Err
		}
		if wr.Spans > 0 {
			res.Written++
		} else {
			res.Skipped++
		}
	}
	return res, nil
}
