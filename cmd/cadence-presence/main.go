// cadence-presence: standalone Windows presence tool. Samples idle time every 30 s and records awake spans
// (and day starts) to %LOCALAPPDATA%\Cadence\spool, with the state machine saved after every event in
// %LOCALAPPDATA%\Cadence\state. Runs as the standard user; needs no admin rights and no network.
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"time"
	_ "time/tzdata"

	"github.com/Lakinstinct/cadence-presence-win/internal/presence"
	"github.com/Lakinstinct/cadence-presence-win/internal/winsys"
)

const version = "1.01"

func defaultRoot() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "Cadence")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".cadence")
}

func main() {
	root := flag.String("root", defaultRoot(), "folder for state/, spool/ and logs/")
	tz := flag.String("tz", "", "IANA time zone for workdays (default: this machine's)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println("cadence-presence", version)
		return
	}
	for _, d := range []string{"state", "spool", "logs"} {
		if err := os.MkdirAll(filepath.Join(*root, d), 0o700); err != nil {
			log.Fatal(err)
		}
	}
	lf, err := os.OpenFile(filepath.Join(*root, "logs", "presence.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		defer lf.Close()
		log.SetOutput(lf)
	}
	loc := time.Local
	if *tz != "" {
		if l, err := time.LoadLocation(*tz); err == nil {
			loc = l
		} else {
			log.Fatalf("unknown time zone %q", *tz)
		}
	}
	cal := presence.StandardCalendar(loc)
	state := presence.NewStateFile(filepath.Join(*root, "state"))
	var restoring *presence.Machine
	switch l := state.Load(); l.Kind {
	case presence.LoadMachine:
		restoring = &l.Machine
		log.Printf("resumed saved presence state")
	case presence.LoadUnreadable:
		log.Printf("saved presence state unreadable: starting fresh")
	}
	writer := &presence.SpoolWriter{Dir: filepath.Join(*root, "spool"), Cal: cal}
	engine := presence.NewEngine(writer, cal, presence.SystemClock{}, presence.StandardRules, restoring, &state)
	engine.OnSaveError = func(err error) { log.Printf("cannot save presence state: %v", err) }
	pipe := presence.NewPipeline(engine, presence.SystemClock{}, presence.StandardRetry, nil, log.Printf)

	sampler := &presence.Sampler{Reader: winsys.Reader{}, Rules: presence.StandardRules,
		Wait: func(sec float64, stop <-chan struct{}) bool {
			t := time.NewTimer(time.Duration(sec * float64(time.Second)))
			defer t.Stop()
			select {
			case <-t.C:
				return true
			case <-stop:
				return false
			}
		}}
	pipe.Start(presence.Multi{&winsys.SessionSource{}, sampler})
	log.Printf("cadence-presence %s started", version)

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	<-sig
	if !pipe.StopAndWait(3 * time.Second) {
		log.Printf("stop timed out: next launch closes the span at its last input")
	}
}
