package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"time"

	"github.com/lakshanir8/applog-win/applog"
	"github.com/lakshanir8/presence-win/internal/logfile"
	"github.com/lakshanir8/presence-win/internal/presence"
	"github.com/lakshanir8/presence-win/internal/winsys"
)

func cmdRun(args []string) int {
	c := newFlags("run")
	tzPoll := c.fs.Duration("tz-poll", 30*time.Second, "")
	ctlPoll := c.fs.Duration("control-poll", 2*time.Second, "")
	if c.parse(args) != nil {
		return 2
	}
	cal, err := c.calendar()
	if err != nil {
		fmt.Fprintln(os.Stderr, "time zone:", err)
		return 2
	}
	if err := c.ensureLayout(); err != nil {
		fmt.Fprintln(os.Stderr, "cannot prepare", c.root+":", err)
		return 1
	}
	lw, err := logfile.Open(c.dir("logs")+string(os.PathSeparator)+"presence.log", logfile.MaxBytes)
	if err == nil {
		defer lw.Close()
		log.SetOutput(lw)
	}
	// A copy that is restarting (zone change) may still be shutting down: wait for it.
	var first bool
	for i := 0; i < 50; i++ {
		first, _ = winsys.SingleInstance("CadencePresence")
		if first {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	if !first {
		fmt.Fprintln(os.Stderr, "cadence-presence is already running")
		return 3
	}
	stopEv, err := winsys.CreateStopEvent()
	if err != nil {
		log.Printf("cannot create the stop event: %v", err)
		return 1
	}

	state := presence.NewStateFile(c.dir("state"))
	var restoring *presence.Machine
	switch l := state.Load(); l.Kind {
	case presence.LoadMachine:
		restoring = &l.Machine
		log.Printf("resumed saved presence state")
	case presence.LoadUnreadable:
		log.Printf("saved presence state unreadable: starting fresh")
	}
	writer := &presence.SpoolWriter{Dir: c.dir("spool"), Cal: cal}
	engine := presence.NewEngine(writer, cal, presence.SystemClock{}, presence.StandardRules, restoring, &state)
	engine.OnSaveError = func(err error) { log.Printf("cannot save presence state: %v", err) }
	pipe := presence.NewPipeline(engine, presence.SystemClock{}, presence.StandardRetry, nil, log.Printf)
	// The fixed-vocabulary app log (SPEC 13): app.log and the Application event log, so Copy diagnostics has
	// what presence did. Records carry outcomes and timings only, never content.
	appLog := applog.System()
	engine.Log = appLog
	pipe.Log = appLog

	sampler := &presence.Sampler{Reader: winsys.Reader{}, Rules: presence.StandardRules, Wait: waitOrStop}
	session := &winsys.SessionSource{OnEndSession: func() { pipe.StopAndWait(time.Second) }}
	pipe.Start(presence.Multi{session, sampler})
	log.Printf("cadence-presence %s started", version)

	ctl := presence.NewControl(c.dir("jobs"))
	var lastCtl time.Time
	tzKey := winsys.TimeZoneKey()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	nextCtl, nextTZ := time.Now(), time.Now().Add(*tzPoll)
	restart := false
loop:
	for {
		if stopEv.Wait(250 * time.Millisecond) {
			log.Printf("stop requested")
			break
		}
		select {
		case <-sig:
			log.Printf("interrupt")
			break loop
		default:
		}
		now := time.Now()
		if !now.Before(nextCtl) {
			ctl.Apply(pipe, &lastCtl)
			nextCtl = now.Add(*ctlPoll)
		}
		if !now.Before(nextTZ) {
			nextTZ = now.Add(*tzPoll)
			if k := winsys.TimeZoneKey(); k != "" && tzKey != "" && k != tzKey {
				log.Printf("time zone changed (%s to %s): restarting to use the new zone", tzKey, k)
				restart = true
				break
			}
		}
	}
	if !pipe.StopAndWait(3 * time.Second) {
		log.Printf("stop timed out: next launch closes the span at its last input")
	}
	if restart {
		if exe, err := os.Executable(); err == nil {
			cmd := exec.Command(exe, os.Args[1:]...)
			if err := cmd.Start(); err != nil {
				log.Printf("cannot restart: %v", err)
			}
		}
	}
	return 0
}

func waitOrStop(sec float64, stop <-chan struct{}) bool {
	t := time.NewTimer(time.Duration(sec * float64(time.Second)))
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-stop:
		return false
	}
}
