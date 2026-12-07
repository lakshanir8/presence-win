package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lakshanir8/presence-win/internal/presence"
	"github.com/lakshanir8/presence-win/internal/winsys"
)

// cmdBackfill adds presence spans from the System event log, labelled powerlog. Safe to run again: spans already
// recorded are skipped (SPEC 8.4; the Windows reference's `cadence presence backfill`).
func cmdBackfill(args []string) int {
	c := newFlags("backfill")
	since := c.fs.String("since", "", "")
	dry := c.fs.Bool("dry-run", false, "")
	file := c.fs.String("file", "", "")
	asJSON := c.fs.Bool("json", false, "")
	if c.parse(args) != nil {
		return 2
	}
	if _, err := time.Parse("2006-01-02", *since); err != nil {
		fmt.Fprintln(os.Stderr, "--since: need a day as YYYY-MM-DD")
		return 2
	}
	cal, err := c.calendar()
	if err != nil {
		fmt.Fprintln(os.Stderr, "time zone:", err)
		return 2
	}
	now := time.Now()
	today := cal.Workday(now).Day
	if *since > today {
		fmt.Fprintf(os.Stderr, "--since: %s is in the future\n", *since)
		return 2
	}
	var text string
	if *file != "" {
		b, err := os.ReadFile(*file)
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot read", *file)
			return 1
		}
		text = string(b)
	} else if text, err = winsys.ReadEventLog(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	parsed := presence.NewPowerLogParser(cal).Parse(text, now)
	var spans []presence.PowerLogSpan
	for _, s := range parsed.Spans {
		if s.Day >= *since && s.Day <= today {
			spans = append(spans, s)
		}
	}
	table := presence.SummarizePowerLog(spans, cal.Loc)
	var res presence.BackfillResult
	if !*dry && len(spans) > 0 {
		if err := c.ensureLayout(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		w := &presence.SpoolWriter{Dir: c.dir("spool"), Cal: cal}
		if res, err = w.Backfill(spans, now); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
	}
	if *asJSON {
		days := []map[string]any{}
		for _, d := range table {
			days = append(days, map[string]any{"date": d.Day, "first": d.First, "last": d.Last, "spans": d.Spans})
		}
		printJSON(map[string]any{"since": *since, "dry_run": *dry, "spans": len(spans), "written": res.Written,
			"skipped": res.Skipped, "malformed": parsed.Malformed, "days": days, "source": "powerlog"})
		return 0
	}
	fmt.Println(humanBackfill(table, len(spans), res, parsed, *since, *dry))
	return 0
}

func plural(n int, w string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, w)
	}
	return fmt.Sprintf("%d %ss", n, w)
}

func clock(rfc string) string {
	if len(rfc) >= 16 {
		return rfc[11:16]
	}
	return rfc
}

func humanBackfill(table []presence.PowerLogDay, spans int, res presence.BackfillResult, parsed presence.PowerLogResult, since string, dry bool) string {
	var l []string
	if len(table) == 0 {
		l = append(l, fmt.Sprintf("No power log spans since %s. The log may no longer hold them.", since))
	} else {
		if dry {
			l = append(l, fmt.Sprintf("Found %s on %s. Nothing written.", plural(spans, "span"), plural(len(table), "day")))
		} else {
			line := fmt.Sprintf("Wrote %s on %s", plural(res.Written, "span"), plural(len(table), "day"))
			if res.Skipped > 0 {
				line += fmt.Sprintf(", %d already recorded", res.Skipped)
			}
			l = append(l, line+".")
		}
		l = append(l, "", "Date        First  Last   Spans")
		for _, r := range table {
			l = append(l, fmt.Sprintf("%s  %s  %s  %d", r.Day, clock(r.First), clock(r.Last), r.Spans))
		}
	}
	if parsed.Malformed > 0 {
		l = append(l, "", fmt.Sprintf("Skipped %s that could not be read.", plural(parsed.Malformed, "line")))
	}
	return strings.Join(l, "\n")
}
