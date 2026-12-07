// cadence-presence: standalone Windows presence tool, a port of the Cadence presence pipeline.
// Runs as the standard user; needs no admin rights and no network. See README.md.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/lakshanir8/presence-win/internal/winsys"
)

const version = "1.02"

const usage = `cadence-presence ` + version + `

  run         sample idle time and record presence (default)
  stop        stop the running copy cleanly (closes the open span)
  status      show whether it runs, the saved state and the autostart entry  [--json]
  pause       pause capture: --minutes N, or --until-resumed
  resume      resume capture
  backfill    add spans from the System event log: --since YYYY-MM-DD [--dry-run] [--file F] [--json]
  install     start at sign-in (per-user Run key, no admin)
  uninstall   remove the sign-in entry
  doctor      check folders, permissions and the idle reader
  version

Global: --root DIR (data folder, default %LOCALAPPDATA%\Cadence), --tz ZONE (default: this machine's)
`

func defaultRoot() string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "Cadence")
	}
	h, _ := os.UserHomeDir()
	return filepath.Join(h, ".cadence")
}

func main() {
	winsys.AttachParentConsole()
	args := os.Args[1:]
	cmd := "run"
	if len(args) > 0 {
		switch args[0] {
		case "--version", "-version", "-v":
			args = []string{"version"}
		case "--help", "-h", "-help":
			args = []string{"help"}
		}
	}
	if len(args) > 0 && len(args[0]) > 0 && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	var code int
	switch cmd {
	case "run":
		code = cmdRun(args)
	case "stop":
		code = cmdStop(args)
	case "status":
		code = cmdStatus(args)
	case "pause":
		code = cmdPause(args)
	case "resume":
		code = cmdResume(args)
	case "backfill":
		code = cmdBackfill(args)
	case "install":
		code = cmdInstall(args)
	case "uninstall":
		code = cmdUninstall(args)
	case "doctor":
		code = cmdDoctor(args)
	case "version", "--version", "-version":
		fmt.Println("cadence-presence", version)
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n%s", cmd, usage)
		code = 2
	}
	os.Exit(code)
}
