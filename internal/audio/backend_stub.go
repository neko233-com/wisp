//go:build !windows

package audio

import "fmt"

type nullBackend struct{}

// NewBackend returns a silent device on platforms without a native backend yet.
// Rendering and export still work.
func NewBackend() Backend { return nullBackend{} }

func (nullBackend) Name() string { return "none" }

func (nullBackend) Start(sr int, render func(out []float32, frames int)) error {
	return fmt.Errorf("audio: no output backend on this platform")
}

func (nullBackend) Stop() {}
