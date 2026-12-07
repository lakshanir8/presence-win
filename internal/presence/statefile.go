package presence

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// StateFile is the presence machine on disk, state/presence-machine.json (SPEC 7.4, 8.4).
// It is saved after every event, so a crash leaves the open span and its last input behind. The next launch hands
// it back to the engine, which closes that span at its last input instead of losing it.
type StateFile struct{ Path string }

const (
	StateFileName    = "presence-machine.json"
	StateFileVersion = 1
	// StateSizeLimit: the file is a few hundred bytes; anything much bigger is not ours.
	StateSizeLimit = 64 * 1024
)

func NewStateFile(stateDir string) StateFile {
	return StateFile{Path: filepath.Join(stateDir, StateFileName)}
}

type LoadKind int

const (
	LoadNone       LoadKind = iota // no file: a first run, or a state that was cleared
	LoadMachine                    // loaded
	LoadUnreadable                 // not ours or not readable now: start fresh, the next event saves a new one
)

type Loaded struct {
	Kind    LoadKind
	Machine Machine
}

type saved struct {
	Machine Machine `json:"machine"`
	V       int     `json:"v"`
}

func (f StateFile) Load() Loaded {
	st, err := os.Stat(f.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Loaded{Kind: LoadNone}
		}
		return Loaded{Kind: LoadUnreadable}
	}
	if !st.Mode().IsRegular() || st.Size() > StateSizeLimit {
		return Loaded{Kind: LoadUnreadable}
	}
	fh, err := os.Open(f.Path)
	if err != nil {
		return Loaded{Kind: LoadUnreadable}
	}
	defer fh.Close()
	b, err := io.ReadAll(io.LimitReader(fh, StateSizeLimit+1))
	if err != nil || len(b) > StateSizeLimit {
		return Loaded{Kind: LoadUnreadable}
	}
	var s saved
	dec := json.NewDecoder(bytesReader(b))
	if err := dec.Decode(&s); err != nil || s.V != StateFileVersion {
		return Loaded{Kind: LoadUnreadable}
	}
	return Loaded{Kind: LoadMachine, Machine: s.Machine}
}

// Save writes the file whole and renames it into place, so a crash never leaves half a file.
func (f StateFile) Save(m Machine) error {
	b, err := json.Marshal(saved{V: StateFileVersion, Machine: m})
	if err != nil {
		return fmt.Errorf("cannot encode the presence state: %w", err)
	}
	b = append(b, '\n')
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(f.Path), ".presence-machine-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, werr := tmp.Write(b)
	if werr == nil {
		werr = tmp.Sync()
	}
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(name)
		if werr != nil {
			return werr
		}
		return cerr
	}
	if err := os.Rename(name, f.Path); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}
