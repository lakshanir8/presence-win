package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
	_ "time/tzdata"

	"github.com/lakshanir8/presence-win/internal/presence"
	"github.com/lakshanir8/presence-win/internal/winsys"
)

type common struct {
	root, tz string
	fs       *flag.FlagSet
}

func newFlags(name string) *common {
	c := &common{fs: flag.NewFlagSet(name, flag.ContinueOnError)}
	c.fs.SetOutput(io.Discard)
	c.fs.StringVar(&c.root, "root", defaultRoot(), "")
	c.fs.StringVar(&c.tz, "tz", "", "")
	return c
}

func (c *common) parse(args []string) error {
	if err := c.fs.Parse(args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return err
	}
	return nil
}

func (c *common) loc() (*time.Location, error) {
	if c.tz == "" {
		return winsys.LocalZone(), nil
	}
	return time.LoadLocation(c.tz)
}

func (c *common) dir(name string) string { return filepath.Join(c.root, name) }

// ensureLayout makes the folders of SPEC 7.4 that this tool uses and restricts the root to the current user.
func (c *common) ensureLayout() error {
	for _, d := range []string{"state", "spool", "jobs", "logs"} {
		if err := os.MkdirAll(c.dir(d), 0o700); err != nil {
			return err
		}
	}
	return winsys.RestrictToCurrentUser(c.root)
}

func (c *common) calendar() (presence.FixedCalendar, error) {
	loc, err := c.loc()
	if err != nil {
		return presence.FixedCalendar{}, err
	}
	return presence.StandardCalendar(loc), nil
}
