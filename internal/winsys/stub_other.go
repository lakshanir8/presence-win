//go:build !windows

package winsys

import (
	"errors"

	"github.com/Lakinstinct/cadence-presence-win/internal/presence"
)

// Reader is a stub off Windows so the logic builds and tests on any OS.
type Reader struct{}

func (Reader) Read() (float64, bool, error) { return 0, false, errors.New("idle reader needs Windows") }

type SessionSource struct{}

func (*SessionSource) Start(func(presence.Event)) {}
func (*SessionSource) Stop()                      {}
