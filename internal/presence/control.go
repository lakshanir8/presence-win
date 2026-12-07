package presence

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// Control is how the command line asks the running process to pause or resume capture (SPEC 5.2). The Mac app
// calls setPaused directly; here the request is a small file in jobs/ ("requests from the app to the agent").
type Control struct{ Path string }

func NewControl(jobsDir string) Control { return Control{Path: filepath.Join(jobsDir, "pause.json")} }

type pauseFile struct {
	Until string `json:"until"` // RFC 3339; empty means resume
}

// Far is "until resumed".
var Far = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)

func (c Control) WritePause(until time.Time) error {
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(pauseFile{Until: until.Format(time.RFC3339)})
	return os.WriteFile(c.Path, append(b, '\n'), 0o600)
}

func (c Control) WriteResume() error {
	if err := os.MkdirAll(filepath.Dir(c.Path), 0o700); err != nil {
		return err
	}
	b, _ := json.Marshal(pauseFile{})
	return os.WriteFile(c.Path, append(b, '\n'), 0o600)
}

// Read returns the requested pause end, or the zero time for none or unreadable.
func (c Control) Read() time.Time {
	st, err := os.Stat(c.Path)
	if err != nil || st.Size() > 4096 {
		return time.Time{}
	}
	b, err := os.ReadFile(c.Path)
	if err != nil {
		return time.Time{}
	}
	var p pauseFile
	if json.Unmarshal(b, &p) != nil || p.Until == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, p.Until)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Apply makes the pipeline match the file. Call it on a short timer; it only acts on a change.
func (c Control) Apply(p *Pipeline, last *time.Time) {
	want := c.Read()
	if want.Equal(*last) {
		return
	}
	*last = want
	p.SetPaused(want)
}
