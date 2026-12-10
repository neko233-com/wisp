//go:build windows

package audio

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Capture goes through winmm's waveIn API, the same DLL and the same plain
// syscalls as playback. That keeps the cgo-free rule: no C, no driver SDK.
var (
	procWaveInGetNumDevs = winmm.NewProc("waveInGetNumDevs")
	procWaveInGetDevCaps = winmm.NewProc("waveInGetDevCapsW")
	procWaveInOpen       = winmm.NewProc("waveInOpen")
	procWaveInClose      = winmm.NewProc("waveInClose")
	procWaveInPrep       = winmm.NewProc("waveInPrepareHeader")
	procWaveInUnprep     = winmm.NewProc("waveInUnprepareHeader")
	procWaveInAddBuf     = winmm.NewProc("waveInAddBuffer")
	procWaveInStart      = winmm.NewProc("waveInStart")
	procWaveInStop       = winmm.NewProc("waveInStop")
	procWaveInReset      = winmm.NewProc("waveInReset")
	procWaveInErrText    = winmm.NewProc("waveInGetErrorTextW")
)

const (
	waveMapperIn   = 0xFFFFFFFF // WAVE_MAPPER
	callbackFunc   = 0x00030000
	wimOpen        = 0x3BE
	wimClose       = 0x3BF
	wimData        = 0x3C0
	inBlockFrames  = 1024
	inBlocks       = 4
	inChanDepth    = 64
)

type waveInCaps struct {
	ManufacturerID uint16
	ProductID      uint16
	DriverVersion  uint32
	Name           [32]uint16
	Formats        uint32
	Channels       uint16
	Reserved       uint16
}

// inputCallbacks routes a waveIn callback to its owner. Passing a Go pointer as
// dwInstance would pin an object the collector may move; the uintptr handed to
// the driver is a key into this table instead.
var (
	inputMu      sync.Mutex
	inputOwners  = map[uintptr]*winInput{}
	inputNextKey atomic.Uintptr
)

// ListInputs enumerates capture devices. A machine with none returns an empty
// slice and no error: that is a supported state, not a failure.
func listWaveInInputs() []InputDevice {
	n0, _, _ := procWaveInGetNumDevs.Call()
	n := int(n0)
	out := make([]InputDevice, 0, n)
	for i := 0; i < n; i++ {
		var caps waveInCaps
		if r, _, _ := procWaveInGetDevCaps.Call(uintptr(i), uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r != 0 {
			continue
		}
		out = append(out, InputDevice{ID: i, Name: syscall.UTF16ToString(caps.Name[:]),
			Channels: int(caps.Channels), Default: i == 0})
	}
	return out
}

type winInput struct {
	hwi     uintptr
	key     uintptr
	sr      int
	ch      int
	hdr     waveHdr
	buf     []byte
	chunks  chan []float32
	done    chan struct{}
	stop    atomic.Bool
	dropped atomic.Int64
	once    sync.Once
	name    string
}

// OpenInput opens device id (negative for the system default) at sr. It asks for
// 16-bit PCM stereo, which every mapper accepts on Windows.
func openWaveInInput(id, sr int) (Input, error) {
	if sr <= 0 {
		sr = 48000
	}
	devs := listWaveInInputs()
	if len(devs) == 0 {
		return nil, ErrNoInputDevice
	}
	dev := uintptr(waveMapperIn)
	name := "default input"
	if id >= 0 && id < len(devs) {
		dev = uintptr(id)
		name = devs[id].Name
	}
	in := &winInput{sr: sr, ch: 2, chunks: make(chan []float32, inChanDepth), done: make(chan struct{}), name: name}
	in.key = inputNextKey.Add(1)
	fmtEx := waveFormatEx{
		FormatTag:      1,
		Channels:       2,
		SamplesPerSec:  uint32(sr),
		AvgBytesPerSec: uint32(sr * 4),
		BlockAlign:     4,
		BitsPerSample:  16,
	}
	cb := syscall.NewCallback(waveInCallback)
	inputMu.Lock()
	inputOwners[in.key] = in
	inputMu.Unlock()
	var hwi uintptr
	r, _, _ := procWaveInOpen.Call(
		uintptr(unsafe.Pointer(&hwi)),
		dev,
		uintptr(unsafe.Pointer(&fmtEx)),
		cb,
		in.key,
		callbackFunc,
	)
	if r != 0 {
		inputMu.Lock()
		delete(inputOwners, in.key)
		inputMu.Unlock()
		return nil, fmt.Errorf("wisp: waveInOpen: %s", waveInError(r))
	}
	in.hwi = hwi
	in.buf = make([]byte, inBlockFrames*4)
	in.hdr = waveHdr{Data: &in.buf[0], BufferLength: uint32(len(in.buf))}
	if r, _, _ := procWaveInPrep.Call(hwi, uintptr(unsafe.Pointer(&in.hdr)), unsafe.Sizeof(in.hdr)); r != 0 {
		in.Stop()
		return nil, fmt.Errorf("wisp: waveInPrepareHeader: %s", waveInError(r))
	}
	if r, _, _ := procWaveInAddBuf.Call(hwi, uintptr(unsafe.Pointer(&in.hdr)), unsafe.Sizeof(in.hdr)); r != 0 {
		in.Stop()
		return nil, fmt.Errorf("wisp: waveInAddBuffer: %s", waveInError(r))
	}
	if r, _, _ := procWaveInStart.Call(hwi); r != 0 {
		in.Stop()
		return nil, fmt.Errorf("wisp: waveInStart: %s", waveInError(r))
	}
	return in, nil
}

func waveInCallback(hwi, msg, instance, p1, p2 uintptr) uintptr {
	if msg != wimData {
		return 0
	}
	inputMu.Lock()
	in := inputOwners[instance]
	inputMu.Unlock()
	if in == nil || in.stop.Load() {
		return 0
	}
	n := int(in.hdr.BytesRecorded)
	block := in.convert(n)
	if block != nil {
		select {
		case in.chunks <- block:
		default:
			// A stalled reader must not block the device thread. Dropping is
			// counted so a take can report that it is short.
			in.dropped.Add(1)
		}
	}
	if !in.stop.Load() {
		procWaveInAddBuf.Call(in.hwi, uintptr(unsafe.Pointer(&in.hdr)), unsafe.Sizeof(in.hdr))
	}
	return 0
}

// convert turns recorded PCM16 into stereo float32.
func (in *winInput) convert(n int) []float32 {
	if n <= 0 || n > len(in.buf) {
		return nil
	}
	frames := n / 4 // stereo 16-bit
	if frames == 0 {
		return nil
	}
	out := make([]float32, frames*2)
	for i := 0; i < frames*2; i++ {
		v := int16(uint16(in.buf[i*2]) | uint16(in.buf[i*2+1])<<8)
		out[i] = float32(v) / 32768
	}
	return out
}

func (in *winInput) Name() string    { return in.name }
func (in *winInput) SampleRate() int { return in.sr }
func (in *winInput) Dropped() int64  { return in.dropped.Load() }

// inReadTimeout is how long Read waits before calling the device dead. A
// virtual endpoint that never delivers (some remote-desktop drivers enumerate
// but stay silent) must not hang a take forever.
const inReadTimeout = 5 * time.Second

func (in *winInput) Read() ([]float32, error) {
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

func (in *winInput) Stop() {
	in.once.Do(func() {
		in.stop.Store(true)
		close(in.done)
		if in.hwi != 0 {
			procWaveInStop.Call(in.hwi)
			procWaveInReset.Call(in.hwi)
			if in.hdr.Flags&whdrPrepared != 0 {
				procWaveInUnprep.Call(in.hwi, uintptr(unsafe.Pointer(&in.hdr)), unsafe.Sizeof(in.hdr))
			}
			procWaveInClose.Call(in.hwi)
			in.hwi = 0
		}
		inputMu.Lock()
		delete(inputOwners, in.key)
		inputMu.Unlock()
	})
}

func waveInError(code uintptr) string {
	var buf [256]uint16
	if r, _, _ := procWaveInErrText.Call(code, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == 0 {
		return syscall.UTF16ToString(buf[:])
	}
	return fmt.Sprintf("code %d", code)
}
