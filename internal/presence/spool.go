package presence

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// SpoolWriter writes what the machine asks for as one NDJSON file per workday: spool/presence-YYYY-MM-DD.ndjson.
// It follows the Mac's recordPresence rules (SPEC 8.4): spans are cut at each day boundary, in whole seconds, only
// what no span of that day already covers is written (a replay writes nothing twice), never past the clock and never
// on a day after today; day.started is written once per day, and not when the day already has activity.
type SpoolWriter struct {
	Dir string
	Cal Calendar
}

type spoolLine struct {
	Type   string `json:"type"` // presence.span | day.started
	Day    string `json:"day"`
	TZ     string `json:"tz"`
	Start  string `json:"start,omitempty"`
	End    string `json:"end,omitempty"`
	At     string `json:"at,omitempty"`
	Source string `json:"source"`
}

const tsLayout = "2006-01-02T15:04:05-07:00"

type iv struct{ a, b int64 } // unix seconds

func (w *SpoolWriter) file(day string) string { return filepath.Join(w.Dir, "presence-"+day+".ndjson") }

func (w *SpoolWriter) read(day string) (covered []iv, started bool, err error) {
	f, err := os.Open(w.file(day))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var l spoolLine
		if json.Unmarshal(sc.Bytes(), &l) != nil {
			continue
		}
		switch l.Type {
		case "day.started":
			started = true
		case "presence.span":
			s, e1 := time.Parse(tsLayout, l.Start)
			e, e2 := time.Parse(tsLayout, l.End)
			if e1 == nil && e2 == nil {
				covered = append(covered, iv{s.Unix(), e.Unix()})
				started = true // first activity is known
			}
		}
	}
	return covered, started, sc.Err()
}

func uncovered(a, b int64, covered []iv) []iv {
	sort.Slice(covered, func(i, j int) bool { return covered[i].a < covered[j].a })
	var out []iv
	cur := a
	for _, c := range covered {
		if c.b <= cur {
			continue
		}
		if c.a >= b {
			break
		}
		if c.a > cur {
			out = append(out, iv{cur, c.a})
		}
		if c.b > cur {
			cur = c.b
		}
	}
	if cur < b {
		out = append(out, iv{cur, b})
	}
	return out
}

func (w *SpoolWriter) append(day string, lines []spoolLine) *StoreFailure {
	if err := os.MkdirAll(w.Dir, 0o700); err != nil {
		return &StoreFailure{FailIO, err}
	}
	f, err := os.OpenFile(w.file(day), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return &StoreFailure{FailIO, err}
	}
	defer f.Close()
	for _, l := range lines {
		b, _ := json.Marshal(l)
		if _, err := f.Write(append(b, '\n')); err != nil {
			return &StoreFailure{FailIO, err}
		}
	}
	if err := f.Sync(); err != nil {
		return &StoreFailure{FailIO, err}
	}
	return nil
}

func (w *SpoolWriter) WritePresence(outputs []Output, now time.Time) (Write, *StoreFailure) {
	var written Write
	if len(outputs) == 0 {
		return written, nil
	}
	today := w.Cal.Workday(now).Day
	for _, o := range outputs {
		switch o.Kind {
		case OutSpan:
			end := o.End
			if end.After(now) {
				end = now
			}
			if !end.After(o.Start) {
				continue
			}
			a, b := o.Start.Unix(), end.Unix()
			cur := a
			for cur < b {
				d := w.Cal.Workday(time.Unix(cur, 0))
				next := w.Cal.DayStart(nextDay(d.Day)).Unix()
				if next <= cur { // unparsable day: refuse rather than loop
					return written, &StoreFailure{FailInvalid, fmt.Errorf("bad day %q", d.Day)}
				}
				pieceEnd := b
				if next < pieceEnd {
					pieceEnd = next
				}
				if d.Day <= today {
					covered, _, err := w.read(d.Day)
					if err != nil {
						return written, &StoreFailure{FailIO, err}
					}
					var lines []spoolLine
					for _, p := range uncovered(cur, pieceEnd, covered) {
						if p.b <= p.a {
							continue
						}
						lines = append(lines, spoolLine{Type: "presence.span", Day: d.Day, TZ: d.Zone,
							Start: time.Unix(p.a, 0).In(locOf(w.Cal, d)).Format(tsLayout),
							End:   time.Unix(p.b, 0).In(locOf(w.Cal, d)).Format(tsLayout), Source: string(o.Source)})
					}
					if len(lines) > 0 {
						if f := w.append(d.Day, lines); f != nil {
							return written, f
						}
						written.Spans += len(lines)
					}
				}
				cur = pieceEnd
			}
		case OutDayStarted:
			if o.Day > today || o.At.After(now) {
				continue
			}
			_, started, err := w.read(o.Day)
			if err != nil {
				return written, &StoreFailure{FailIO, err}
			}
			if started {
				continue
			}
			loc := time.Local
			if l, err := time.LoadLocation(o.Zone); err == nil {
				loc = l
			}
			if f := w.append(o.Day, []spoolLine{{Type: "day.started", Day: o.Day, TZ: o.Zone,
				At: o.At.In(loc).Format(tsLayout), Source: string(SourceInput)}}); f != nil {
				return written, f
			}
			written.DayStarts++
		}
	}
	return written, nil
}

func nextDay(day string) string {
	t, err := time.Parse("2006-01-02", day)
	if err != nil {
		return day
	}
	return t.AddDate(0, 0, 1).Format("2006-01-02")
}

func locOf(_ Calendar, d Day) *time.Location {
	if l, err := time.LoadLocation(d.Zone); err == nil {
		return l
	}
	return time.Local
}
