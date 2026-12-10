//go:build windows

package audio

// The WASAPI output backend. It is the default on machines where WASAPI opens,
// because its 20 ms buffer is a third of waveOut's 64 ms of queued audio.

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"unsafe"
)

type wasapiBackend struct {
	mu     sync.Mutex
	id     int
	sr     int
	stream *wasapiStream
	render func([]float32, int)
	stop   atomic.Bool
	wg     sync.WaitGroup
	label  string
	last   atomic.Value // string: the last pump error, for state
}

// newWASAPIOutput opens the output backend on endpoint id (-1 = console
// default). It does not touch the device until Start.
func newWASAPIOutput(id int) Backend { return &wasapiBackend{id: id, label: "WASAPI"} }

func (b *wasapiBackend) Name() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.label
}

func (b *wasapiBackend) Start(sr int, render func([]float32, int)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stream != nil {
		return fmt.Errorf("audio: device already open")
	}
	client, err := openAudioClient(eRender, b.id)
	if err != nil {
		return err
	}
	s, err := initStream(client, sr, false, 0)
	if err != nil {
		comRelease(client)
		return err
	}
	b.sr = sr
	b.render = render
	b.stop.Store(false)
	// Prime the buffer before starting: the engine only signals once a full
	// period has gone by, and an unprimed start is an audible pop.
	b.prime(s)
	if err := s.start(); err != nil {
		s.stopAndClose()
		return err
	}
	b.stream = s
	if eps, err := listEndpoints(eRender); err == nil {
		for _, ep := range eps {
			if ep.def && b.id < 0 {
				b.label = "WASAPI · " + ep.name
			} else if b.id == ep.index && b.id >= 0 {
				b.label = "WASAPI · " + ep.name
			}
		}
	}
	b.wg.Add(1)
	go b.pump()
	return nil
}

// prime fills the whole client buffer with real audio so the first event has
// nothing to catch up on.
func (b *wasapiBackend) prime(s *wasapiStream) {
	if s.bufFrames <= 0 || b.render == nil {
		return
	}
	var data *byte
	if h := comCall(s.service, 3, uintptr(s.bufFrames), uintptr(unsafe.Pointer(&data))); int32(h) < 0 || data == nil {
		return
	}
	scratch := make([]float32, s.bufFrames*2)
	b.render(scratch, s.bufFrames)
	s.writeBlock(data, s.bufFrames, scratch)
	comCall(s.service, 4, uintptr(s.bufFrames), 0)
}

func (b *wasapiBackend) pump() {
	defer b.wg.Done()
	// COM apartment membership is per OS thread, so the pump pins its thread and
	// enters the MTA itself rather than inheriting it from whoever called Start.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	comInit()
	s := b.stream
	if s == nil {
		return
	}
	s.renderLoop(&b.stop, b.render, func(err error) { b.last.Store(err.Error()) })
}

// LastError reports what the pump hit, if anything. It is empty on a healthy
// device and is surfaced through `state` so an agent can see a failing endpoint
// instead of a silent transport.
func (b *wasapiBackend) LastError() string {
	v := b.last.Load()
	if v == nil {
		return ""
	}
	return v.(string)
}

func (b *wasapiBackend) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stream == nil {
		return
	}
	b.stop.Store(true)
	b.wg.Wait()
	b.stream.stopAndClose()
	b.stream = nil
}

// OutputLatencyFrames is what the engine still holds plus the client's own
// stream latency: the measured floor for the user's typed compensation.
func (b *wasapiBackend) OutputLatencyFrames() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stream == nil {
		return 0
	}
	return b.stream.queuedFrames()
}

// OutputEndpoints lists the render devices for the inspector and `output list`.
func OutputEndpoints() []InputDevice {
	eps, err := listEndpoints(eRender)
	if err != nil {
		return nil
	}
	out := make([]InputDevice, 0, len(eps))
	for _, ep := range eps {
		out = append(out, InputDevice{ID: ep.index, Name: ep.name, Channels: 2, Default: ep.def})
	}
	return out
}
