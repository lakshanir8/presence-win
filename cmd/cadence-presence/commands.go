package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/lakshanir8/presence-win/internal/presence"
	"github.com/lakshanir8/presence-win/internal/winsys"
)

func printJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func cmdStop(args []string) int {
	c := newFlags("stop")
	if c.parse(args) != nil {
		return 2
	}
	if !winsys.SignalStop() {
		fmt.Println("cadence-presence is not running")
		return 1
	}
	// Wait for it to go.
	for i := 0; i < 50; i++ {
		if !winsys.IsRunning() {
			fmt.Println("stopped")
			return 0
		}
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Fprintln(os.Stderr, "asked it to stop; it is still shutting down")
	return 1
}

func cmdStatus(args []string) int {
	c := newFlags("status")
	asJSON := c.fs.Bool("json", false, "")
	if c.parse(args) != nil {
		return 2
	}
	loaded := presence.NewStateFile(c.dir("state")).Load()
	st := map[string]any{"version": version, "running": winsys.IsRunning(), "root": c.root, "autostart": winsys.Autostart()}
	ctl := presence.NewControl(c.dir("jobs")).Read()
	if !ctl.IsZero() && time.Now().Before(ctl) {
		st["paused_until"] = ctl.Format(time.RFC3339)
	}
	switch loaded.Kind {
	case presence.LoadNone:
		st["state"] = "none"
	case presence.LoadUnreadable:
		st["state"] = "unreadable"
	default:
		st["state"] = loaded.Machine.Snapshot()
	}
	if *asJSON {
		printJSON(st)
		return 0
	}
	fmt.Printf("cadence-presence %s\nrunning:   %v\nroot:      %s\n", version, st["running"], c.root)
	if a := st["autostart"].(string); a != "" {
		fmt.Printf("autostart: %s\n", a)
	} else {
		fmt.Println("autostart: not installed")
	}
	if p, ok := st["paused_until"]; ok {
		fmt.Printf("paused until %v\n", p)
	}
	switch v := st["state"].(type) {
	case string:
		fmt.Println("state:    ", v)
	case presence.Snapshot:
		fmt.Printf("span open: %v (locked %v, asleep %v)\n", v.Open, v.Locked, v.Asleep)
	}
	return 0
}

func cmdPause(args []string) int {
	c := newFlags("pause")
	minutes := c.fs.Int("minutes", 0, "")
	until := c.fs.Bool("until-resumed", false, "")
	if c.parse(args) != nil {
		return 2
	}
	if (*minutes <= 0) == !*until {
		fmt.Fprintln(os.Stderr, "give --minutes N or --until-resumed")
		return 2
	}
	if err := c.ensureLayout(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	end := presence.Far
	if !*until {
		end = time.Now().Add(time.Duration(*minutes) * time.Minute)
	}
	if err := presence.NewControl(c.dir("jobs")).WritePause(end); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if *until {
		fmt.Println("capture paused until resumed")
	} else {
		fmt.Println("capture paused until", end.Format(time.RFC3339))
	}
	return 0
}

func cmdResume(args []string) int {
	c := newFlags("resume")
	if c.parse(args) != nil {
		return 2
	}
	if err := c.ensureLayout(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	if err := presence.NewControl(c.dir("jobs")).WriteResume(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("capture resumed")
	return 0
}

func cmdInstall(args []string) int {
	c := newFlags("install")
	if c.parse(args) != nil {
		return 2
	}
	exe, err := os.Executable()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	extra := []string{"run"}
	if c.root != defaultRoot() {
		extra = append(extra, "--root", `"`+c.root+`"`)
	}
	if c.tz != "" {
		extra = append(extra, "--tz", c.tz)
	}
	if err := winsys.InstallAutostart(exe, extra...); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("will start at sign-in:", winsys.Autostart())
	return 0
}

func cmdUninstall(args []string) int {
	c := newFlags("uninstall")
	if c.parse(args) != nil {
		return 2
	}
	if err := winsys.UninstallAutostart(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	fmt.Println("sign-in entry removed")
	return 0
}

func cmdDoctor(args []string) int {
	c := newFlags("doctor")
	if c.parse(args) != nil {
		return 2
	}
	bad := 0
	check := func(ok bool, what, detail string) {
		mark := "ok  "
		if !ok {
			mark = "FAIL"
			bad++
		}
		fmt.Printf("%s %s %s\n", mark, what, detail)
	}
	err := c.ensureLayout()
	check(err == nil, "folders", fmt.Sprint(c.root, errStr(err)))
	if entries, aerr := winsys.ACLEntries(c.root); aerr == nil {
		open := ""
		for _, e := range entries {
			l := strings.ToLower(e)
			for _, w := range []string{"everyone:", "\\users:", "authenticated users:", "builtin\\users", "nt authority\\system:", "builtin\\administrators:"} {
				if strings.Contains(l, w) {
					open = e
				}
			}
		}
		check(open == "" && len(entries) > 0, "permissions", fmt.Sprintf("%d entr(ies), owner only %s", len(entries), open))
	} else if os.PathSeparator == '\\' {
		check(false, "permissions", aerr.Error())
	}
	idle, _, rerr := winsys.Reader{}.Read()
	check(rerr == nil, "idle reader", fmt.Sprintf("%.0f s%s", idle, errStr(rerr)))
	l := presence.NewStateFile(c.dir("state")).Load()
	check(l.Kind != presence.LoadUnreadable, "state file", map[presence.LoadKind]string{presence.LoadNone: "none yet", presence.LoadMachine: "readable", presence.LoadUnreadable: "unreadable"}[l.Kind])
	if bad > 0 {
		return 1
	}
	return 0
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	return ": " + err.Error()
}
