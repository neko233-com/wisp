//go:build windows

package audio

// The ASIO output backend and the ASIO capture endpoint. Both ride the same
// session: ASIO gives a driver one client, and an interface that plays while it
// records is the normal case in a DAW.

import (
	"fmt"
	"sync"
)

type asioBackend struct {
	mu     sync.Mutex
	s      *asioSession
	render renderFn
}

// newASIOOutput selects the ASIO path. The driver is opened on Start, so a
// machine without one is detected at play time, not at launch.
func newASIOOutput() Backend { return &asioBackend{} }

func (b *asioBackend) Name() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.s == nil {
		return "ASIO"
	}
	return "ASIO · " + b.s.name
}

func (b *asioBackend) Start(sr int, render func([]float32, int)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.s != nil {
		return fmt.Errorf("audio: device already open")
	}
	s, err := openASIOSession("", sr, 2, 0)
	if err != nil {
		return err
	}
	fn := renderFn(render)
	s.render.Store(&fn)
	if err := s.start(); err != nil {
		s.render.Store(nil)
		s.release()
		return err
	}
	b.s = s
	b.render = fn
	return nil
}

func (b *asioBackend) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.s == nil {
		return
	}
	b.s.render.Store(nil)
	b.s.stop()
	b.s.release()
	b.s = nil
}

// OutputLatencyFrames is the driver's reported output latency plus one buffer:
// what is queued when the callback asks for the next block.
func (b *asioBackend) OutputLatencyFrames() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.s == nil {
		return 0
	}
	return b.s.latencyOut + b.s.frames
}

// ControlPanel opens the driver's own settings dialog.
func (b *asioBackend) ControlPanel() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.s.ControlPanel()
}

// ASIODriverNames lists the installed drivers for `state` and the CLI.
func ASIODriverNames() []string {
	ds := ListASIODrivers()
	out := make([]string, 0, len(ds))
	for _, d := range ds {
		out = append(out, d.Name)
	}
	return out
}

// asioInput is a capture endpoint on the same session as playback. Two
// references to one driver is the only layout ASIO supports, so a take while
// monitoring does not fight the output for the device.
type asioInput struct {
	s      *asioSession
	chunks chan []float32
	done   chan struct{}
	name   string
	sr     int
	once   sync.Once
}

func openASIOInput(sr int) (Input, error) {
	s, err := openASIOSession("", sr, 0, 2)
	if err != nil {
		return nil, err
	}
	in := &asioInput{
		s:      s,
		chunks: make(chan []float32, inChanDepth),
		done:   make(chan struct{}),
		name:   "ASIO · " + s.name,
		sr:     sr,
	}
	ch := in.chunks
	s.capture.Store(&ch)
	if err := s.start(); err != nil {
		s.capture.Store(nil)
		s.release()
		return nil, err
	}
	return in, nil
}

func (in *asioInput) Name() string    { return in.name }
func (in *asioInput) SampleRate() int { return in.sr }

func (in *asioInput) Read() ([]float32, error) {
	select {
	case b := <-in.chunks:
		return b, nil
	case <-in.done:
		return nil, ErrNoInputDevice
	}
}

func (in *asioInput) Stop() {
	in.once.Do(func() {
		in.s.capture.Store(nil)
		in.s.stop()
		in.s.release()
		close(in.done)
	})
}
