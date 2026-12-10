//go:build windows

package audio

// WASAPI capture. It replaces waveIn as the default input for the same reason
// it replaces waveOut: the shared engine's event callback delivers blocks every
// 10 ms instead of the 40-60 ms a waveIn buffer implies, and the block boundary
// is what a take is quantised to.

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

// waveInIDBase keeps the legacy waveIn device numbers from colliding with the
// WASAPI endpoint indexes that now occupy 0..999.
const waveInIDBase = 1000

type wasapiInput struct {
	s       *wasapiStream
	name    string
	sr      int
	chunks  chan []float32
	done    chan struct{}
	stop    atomic.Bool
	dropped atomic.Int64
	once    sync.Once
	wg      sync.WaitGroup
}

// openWASAPIInput opens capture endpoint id (-1 = console default).
func openWASAPIInput(id, sr int) (Input, error) {
	client, err := openAudioClient(eCapture, id)
	if err != nil {
		return nil, err
	}
	s, err := initStream(client, sr, true, 0)
	if err != nil {
		comRelease(client)
		return nil, err
	}
	in := &wasapiInput{
		s:      s,
		name:   "WASAPI capture",
		sr:     sr,
		chunks: make(chan []float32, inChanDepth),
		done:   make(chan struct{}),
	}
	if eps, err := listEndpoints(eCapture); err == nil {
		for _, ep := range eps {
			if (id < 0 && ep.def) || (id >= 0 && id == ep.index) {
				in.name = ep.name
			}
		}
	}
	if err := s.start(); err != nil {
		s.stopAndClose()
		return nil, err
	}
	in.wg.Add(1)
	go in.pump()
	return in, nil
}

func (in *wasapiInput) pump() {
	defer in.wg.Done()
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	comInit()
	s := in.s
	for !in.stop.Load() {
		if !waitEvent(s.event, 200) {
			continue
		}
		// One event can expose several packets; drain until the engine says it
		// has nothing left, or a slow reader accumulates a backlog.
		for !in.stop.Load() {
			var data *byte
			var frames, flags uint32
			var devPos, qpcPos uint64
			h := comCall(s.service, 3,
				uintptr(unsafe.Pointer(&data)),
				uintptr(unsafe.Pointer(&frames)),
				uintptr(unsafe.Pointer(&flags)),
				uintptr(unsafe.Pointer(&devPos)),
				uintptr(unsafe.Pointer(&qpcPos)))
			if int32(h) < 0 || frames == 0 || data == nil {
				break
			}
			var block []float32
			if flags&bufferFlagsSilent != 0 {
				block = make([]float32, int(frames)*2)
			} else {
				block = s.readBlock(data, int(frames))
			}
			comCall(s.service, 4, uintptr(frames))
			if s.rs != nil {
				// The device runs at its own rate; a take has to arrive at the
				// project's rate or it plays back transposed.
				s.rs.Write(block)
				block = s.rs.ReadAll()
				if block == nil {
					continue
				}
			}
			select {
			case in.chunks <- block:
			default:
				// A stalled reader must not stall the device thread.
				in.dropped.Add(1)
			}
		}
	}
}

func (in *wasapiInput) Name() string    { return in.name }
func (in *wasapiInput) SampleRate() int { return in.sr }
func (in *wasapiInput) Dropped() int64  { return in.dropped.Load() }

func (in *wasapiInput) Read() ([]float32, error) {
	select {
	case b, ok := <-in.chunks:
		if !ok {
			return nil, ErrNoInputDevice
		}
		return b, nil
	case <-in.done:
		return nil, ErrNoInputDevice
	case <-time.After(inReadTimeout):
		if in.stop.Load() {
			return nil, ErrNoInputDevice
		}
		return nil, fmt.Errorf("wisp: input device %q delivered no audio for %s", in.name, inReadTimeout)
	}
}

func (in *wasapiInput) Stop() {
	in.once.Do(func() {
		in.stop.Store(true)
		close(in.done)
		in.wg.Wait()
		in.s.stopAndClose()
	})
}
