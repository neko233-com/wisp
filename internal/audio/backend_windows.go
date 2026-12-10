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

var (
	winmm                 = syscall.NewLazyDLL("winmm.dll")
	procWaveOutOpen       = winmm.NewProc("waveOutOpen")
	procWaveOutClose      = winmm.NewProc("waveOutClose")
	procWaveOutPrep       = winmm.NewProc("waveOutPrepareHeader")
	procWaveOutWrite      = winmm.NewProc("waveOutWrite")
	procWaveOutReset      = winmm.NewProc("waveOutReset")
	procWaveOutUnprep     = winmm.NewProc("waveOutUnprepareHeader")
	procWaveOutGetPos     = winmm.NewProc("waveOutGetPosition")
)

const (
	waveMapper     = 0xFFFFFFFF
	whdrDone       = 1
	whdrPrepared   = 2
	outBuffers     = 3
	outBlockFrames = 1024
	// timeSamples is the MMTIME flag asking waveOutGetPosition to answer in
	// sample frames rather than milliseconds.
	timeSamples = 0x0004
)

// mmtime is the MMTIME union's two-word head: a type tag plus the value the tag
// selects. Only the sample count is read here.
type mmtime struct {
	Type   uint32
	Sample uint32
}

type waveHdr struct {
	Data          *byte
	BufferLength  uint32
	BytesRecorded uint32
	User          uintptr
	Flags         uint32
	Loops         uint32
	Next          *waveHdr
	Reserved      uintptr
}

// winBackend is the waveOut fallback. It is selected only when ASIO and WASAPI
// both decline the device: 64 ms of queue is worse than either, but it works on
// hardware that predates the shared engine.
type winBackend struct {
	mu      sync.Mutex
	hwo     uintptr
	hdrs    []waveHdr
	bufs    [][]byte
	pcm     []int16
	render  func([]float32, int)
	scratch []float32
	stop    atomic.Bool
	wg      sync.WaitGroup
	sr      int
	// written counts the frames handed to the device; the difference against the
	// device's own position is the queue it is still holding.
	written atomic.Int64
}

// NewBackend for the waveOut path lives in backend_select_windows.go: the
// selector decides which stack runs.

func (b *winBackend) Name() string { return "Windows WaveOut" }

func (b *winBackend) Start(sr int, render func(out []float32, frames int)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hwo != 0 {
		return fmt.Errorf("audio: device already open")
	}
	b.sr = sr
	b.render = render
	b.stop.Store(false)
	fmtEx := waveFormatEx{
		FormatTag:      1,
		Channels:       2,
		SamplesPerSec:  uint32(sr),
		AvgBytesPerSec: uint32(sr * 4),
		BlockAlign:     4,
		BitsPerSample:  16,
	}
	var hwo uintptr
	r, _, _ := procWaveOutOpen.Call(
		uintptr(unsafe.Pointer(&hwo)),
		uintptr(waveMapper),
		uintptr(unsafe.Pointer(&fmtEx)),
		0, 0, 0,
	)
	if r != 0 {
		return fmt.Errorf("audio: waveOutOpen failed (code %d)", r)
	}
	b.hwo = hwo
	b.hdrs = make([]waveHdr, outBuffers)
	b.bufs = make([][]byte, outBuffers)
	b.scratch = make([]float32, outBlockFrames*2)
	b.pcm = make([]int16, outBlockFrames*2)
	for i := 0; i < outBuffers; i++ {
		buf := make([]byte, outBlockFrames*4)
		b.bufs[i] = buf
		b.hdrs[i] = waveHdr{Data: &buf[0], BufferLength: uint32(len(buf))}
		r, _, _ := procWaveOutPrep.Call(b.hwo, uintptr(unsafe.Pointer(&b.hdrs[i])), unsafe.Sizeof(b.hdrs[i]))
		if r != 0 {
			b.closeLocked()
			return fmt.Errorf("audio: waveOutPrepareHeader failed (code %d)", r)
		}
	}
	for i := 0; i < outBuffers; i++ {
		b.fill(i)
		if r, _, _ := procWaveOutWrite.Call(b.hwo, uintptr(unsafe.Pointer(&b.hdrs[i])), unsafe.Sizeof(b.hdrs[i])); r != 0 {
			b.closeLocked()
			return fmt.Errorf("audio: waveOutWrite failed (code %d)", r)
		}
	}
	b.wg.Add(1)
	go b.pump()
	return nil
}

func (b *winBackend) pump() {
	defer b.wg.Done()
	for !b.stop.Load() {
		busy := false
		for i := 0; i < outBuffers; i++ {
			flags := b.hdrs[i].Flags
			if flags&whdrDone == 0 {
				busy = true
				continue
			}
			if b.stop.Load() {
				return
			}
			b.fill(i)
			procWaveOutWrite.Call(b.hwo, uintptr(unsafe.Pointer(&b.hdrs[i])), unsafe.Sizeof(b.hdrs[i]))
		}
		if !busy {
			time.Sleep(2 * time.Millisecond)
		} else {
			time.Sleep(time.Millisecond)
		}
	}
}

// fill renders one block into buffer i as 16 bit PCM.
func (b *winBackend) fill(i int) {
	if b.render == nil {
		return
	}
	clear(b.scratch)
	b.render(b.scratch, outBlockFrames)
	for j := 0; j < outBlockFrames*2; j++ {
		v := b.scratch[j]
		if v > 1 {
			v = 1
		}
		if v < -1 {
			v = -1
		}
		b.pcm[j] = int16(v * 32767)
	}
	buf := b.bufs[i]
	for j := 0; j < outBlockFrames*2; j++ {
		v := uint16(b.pcm[j])
		buf[j*2] = byte(v)
		buf[j*2+1] = byte(v >> 8)
	}
	b.hdrs[i].BufferLength = uint32(len(buf))
	b.written.Add(outBlockFrames)
}

// OutputLatencyFrames is how many frames the device has queued but not played.
// It is the hardware half of the round trip; the input half is the driver's,
// and Windows does not report it.
func (b *winBackend) OutputLatencyFrames() int {
	if b.hwo == 0 {
		return 0
	}
	var pos mmtime
	pos.Type = timeSamples
	r, _, _ := procWaveOutGetPos.Call(b.hwo, uintptr(unsafe.Pointer(&pos)), unsafe.Sizeof(pos))
	if r != 0 || pos.Type != timeSamples {
		return 0
	}
	queued := b.written.Load() - int64(pos.Sample)
	if queued < 0 || queued > int64(outBlockFrames*outBuffers) {
		return 0
	}
	return int(queued)
}

func (b *winBackend) Stop() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hwo == 0 {
		return
	}
	b.stop.Store(true)
	procWaveOutReset.Call(b.hwo)
	b.wg.Wait()
	b.closeLocked()
}

func (b *winBackend) closeLocked() {
	for i := range b.hdrs {
		if b.hdrs[i].Flags&whdrPrepared != 0 {
			procWaveOutUnprep.Call(b.hwo, uintptr(unsafe.Pointer(&b.hdrs[i])), unsafe.Sizeof(b.hdrs[i]))
		}
	}
	if b.hwo != 0 {
		procWaveOutClose.Call(b.hwo)
		b.hwo = 0
	}
	b.hdrs = nil
	b.bufs = nil
}
