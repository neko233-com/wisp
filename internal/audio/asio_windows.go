//go:build windows

package audio

// ASIO, loaded as a plain DLL and driven through its C entry points.
//
// ASIO drivers are in-process DLLs that export a flat C API (ASIOInit,
// ASIOCreateBuffers, ...) on top of a C++ object. The SDK's C++ headers are not
// needed for that: the driver owns the object, the DLL exports are the contract,
// and the double-buffered channel pointers arrive through a callback. So the
// whole thing is LoadLibrary + GetProcAddress + one callback, with no C, no cgo
// and no SDK.
//
// The driver list comes from HKLM\SOFTWARE\ASIO, where every registered driver
// leaves its name and CLSID; the CLSID resolves to the DLL in InprocServer32.
// That is the same route every non-SDK client takes.

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

const (
	// aseOK is ASE_OK: the one success code the ASIO API reports.
	aseOK = 0
	// aseSuccess is ASE_SUCCESS, returned by the ASIO 2.x extensions.
	aseSuccess = 0x3F4847A0

	// Sample types an ASIO driver can expose for a channel.
	asioInt16LSB   = 8
	asioInt24LSB   = 9
	asioInt32LSB   = 10
	asioFloat32LSB = 11
	asioFloat64LSB = 12
)

// ASIODriver is one registered driver.
type ASIODriver struct {
	Name  string `json:"name"`
	CLSID string `json:"clsid"`
	DLL   string `json:"dll"`
}

// asioDriverInfo mirrors ASIODriverInfo, the struct ASIOInit fills in. The
// layout is fixed by the SDK header and must not be reordered.
type asioDriverInfo struct {
	asioVersion   int32
	driverVersion int32
	name          [32]byte
	errorMessage  [124]byte
	sysRef        uintptr
}

// asioBufferInfo mirrors ASIOBufferInfo. The two pointers are the driver's
// double buffer for one channel.
type asioBufferInfo struct {
	isInput    int32
	channelNum int32
	buffers    [2]unsafe.Pointer
}

// asioChannelInfo mirrors ASIOChannelInfo.
type asioChannelInfo struct {
	channel     int32
	isInput     int32
	isActive    int32
	channelGroup int32
	sampleType  int32
	name        [32]byte
}

// asioCallbacks mirrors ASIOCallbacks: four function pointers, the second and
// third of which Wisp leaves nil.
type asioCallbacks struct {
	bufferSwitch         uintptr
	sampleRateDidChange  uintptr
	asioMessage          uintptr
	bufferSwitchTimeInfo uintptr
}

// asioLibrary is the DLL and the exports used. Every call goes through
// LazyProc, so a driver missing an optional export fails at the call site
// rather than at load time.
type asioLibrary struct {
	dll             *syscall.LazyDLL
	init            *syscall.LazyProc
	exit            *syscall.LazyProc
	getChannels     *syscall.LazyProc
	getBufferSize   *syscall.LazyProc
	getSampleRate   *syscall.LazyProc
	canSampleRate   *syscall.LazyProc
	setSampleRate   *syscall.LazyProc
	getChannelInfo  *syscall.LazyProc
	createBuffers   *syscall.LazyProc
	disposeBuffers  *syscall.LazyProc
	start           *syscall.LazyProc
	stop            *syscall.LazyProc
	controlPanel    *syscall.LazyProc
	getLatencies    *syscall.LazyProc
	outputReady     *syscall.LazyProc
}

func loadASIOLibrary(path string) (*asioLibrary, error) {
	dll := syscall.NewLazyDLL(path)
	if err := dll.Load(); err != nil {
		return nil, fmt.Errorf("audio: ASIO driver %q: %w", path, err)
	}
	lib := &asioLibrary{
		dll:            dll,
		init:           dll.NewProc("ASIOInit"),
		exit:           dll.NewProc("ASIOExit"),
		getChannels:    dll.NewProc("ASIOGetChannels"),
		getBufferSize:  dll.NewProc("ASIOGetBufferSize"),
		getSampleRate:  dll.NewProc("ASIOGetSampleRate"),
		canSampleRate:  dll.NewProc("ASIOCanSampleRate"),
		setSampleRate:  dll.NewProc("ASIOSetSampleRate"),
		getChannelInfo: dll.NewProc("ASIOGetChannelInfo"),
		createBuffers:  dll.NewProc("ASIOCreateBuffers"),
		disposeBuffers: dll.NewProc("ASIODisposeBuffers"),
		start:          dll.NewProc("ASIOStart"),
		stop:           dll.NewProc("ASIOStop"),
		controlPanel:   dll.NewProc("ASIOControlPanel"),
		getLatencies:   dll.NewProc("ASIOGetLatencies"),
		outputReady:    dll.NewProc("ASIOOutputReady"),
	}
	if err := lib.init.Find(); err != nil {
		return nil, fmt.Errorf("audio: %q is not an ASIO driver (no ASIOInit)", path)
	}
	return lib, nil
}

// ListASIODrivers reads the registry key ASIO drivers register under. A machine
// without a driver returns an empty slice: that is the normal case, not an
// error, and the selector falls back to WASAPI.
func ListASIODrivers() []ASIODriver {
	var out []ASIODriver
	roots := []struct {
		key  registry.Key
		view uint32
	}{
		{registry.LOCAL_MACHINE, registry.WOW64_64KEY},
		{registry.LOCAL_MACHINE, registry.WOW64_32KEY},
	}
	seen := map[string]bool{}
	for _, root := range roots {
		k, err := registry.OpenKey(root.key, `SOFTWARE\ASIO`, registry.READ|root.view)
		if err != nil {
			continue
		}
		names, err := k.ReadSubKeyNames(-1)
		if err != nil {
			k.Close()
			continue
		}
		for _, name := range names {
			sub, err := registry.OpenKey(k, name, registry.READ|root.view)
			if err != nil {
				continue
			}
			clsid, _, _ := sub.GetStringValue("CLSID")
			desc, _, _ := sub.GetStringValue("Description")
			sub.Close()
			if clsid == "" || seen[clsid] {
				continue
			}
			dll := asioDLLForCLSID(clsid)
			if dll == "" {
				continue
			}
			seen[clsid] = true
			if desc == "" {
				desc = name
			}
			out = append(out, ASIODriver{Name: desc, CLSID: clsid, DLL: dll})
		}
		k.Close()
	}
	return out
}

// asioDLLForCLSID resolves the registered in-process server for a CLSID.
func asioDLLForCLSID(clsid string) string {
	for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
		k, err := registry.OpenKey(registry.CLASSES_ROOT, `CLSID\`+clsid+`\InprocServer32`, registry.READ|view)
		if err != nil {
			continue
		}
		val, _, err := k.GetStringValue("")
		k.Close()
		if err == nil && val != "" {
			return val
		}
	}
	return ""
}

// renderFn is the callback shape a backend supplies. It is named so the session
// can hold it in an atomic pointer: the driver thread reads it while the UI
// thread swaps it, and a plain field would be a data race.
type renderFn func([]float32, int)

// asioSession is one open driver with its buffers created. ASIO allows a single
// client per driver, so the output backend and a capture take share this object
// rather than each opening the DLL.
type asioSession struct {
	lib    *asioLibrary
	name   string
	sr     int
	frames int
	infos  []asioBufferInfo
	nOut   int
	nIn    int
	// sampleType is the driver's native per-channel type; every channel is
	// converted to or from float32 stereo at the edge.
	sampleType int32
	latencyIn  int
	latencyOut int

	mu      sync.Mutex
	render  atomic.Pointer[renderFn]
	capture atomic.Pointer[chan []float32]
	scratch []float32
	running atomic.Bool
	refs    int
	err     atomic.Value // string
}

var (
	asioMu      sync.Mutex
	asioCurrent *asioSession
	asioLive    atomic.Pointer[asioSession]
	asioCB      = syscall.NewCallback(asioBufferSwitch)
)

// ASIOStatus is what `state` and the inspector report about the ASIO layer.
type ASIOStatus struct {
	Driver  string `json:"driver"`
	Loaded  bool   `json:"loaded"`
	Rate    int    `json:"rate"`
	Buffer  int    `json:"buffer"`
	Latency int    `json:"latencyMs"`
	Error   string `json:"error"`
}

// CurrentASIO reports the live session, if any.
func CurrentASIO() ASIOStatus {
	s := asioLive.Load()
	if s == nil {
		return ASIOStatus{}
	}
	st := ASIOStatus{Driver: s.name, Loaded: true, Rate: s.sr, Buffer: s.frames}
	if s.sr > 0 {
		st.Latency = (s.latencyOut + s.frames) * 1000 / s.sr
	}
	if v := s.err.Load(); v != nil {
		st.Error = v.(string)
	}
	return st
}

// asioBufferSwitch is the driver's audio callback. It runs on the driver's
// thread and must never block or allocate.
func asioBufferSwitch(index, processNow uintptr) uintptr {
	s := asioLive.Load()
	if s == nil {
		return 0
	}
	s.process(int(index))
	return 0
}

// process fills the driver's output channels and drains its input channels for
// one buffer. Called from the driver thread.
func (s *asioSession) process(idx int) {
	if idx < 0 || idx > 1 {
		return
	}
	r := s.render.Load()
	if r != nil && s.nOut > 0 {
		render := *r
		frames := s.frames
		if cap(s.scratch) < frames*2 {
			// Allocating here is forbidden in steady state; this only happens if
			// the driver changes its buffer size under us, which is a reopen.
			return
		}
		out := s.scratch[:frames*2]
		clear(out)
		render(out, frames)
		for ch := 0; ch < s.nOut && ch < 2; ch++ {
			p := s.infos[ch].buffers[idx]
			if p == nil {
				continue
			}
			writeASIOChannel(p, frames, s.sampleType, out, ch)
		}
		// Any extra output channels stay silent rather than repeating the mix.
		for ch := 2; ch < s.nOut; ch++ {
			if p := s.infos[ch].buffers[idx]; p != nil {
				silenceASIOChannel(p, frames, s.sampleType)
			}
		}
		if s.lib.outputReady != nil {
			s.lib.outputReady.Call()
		}
	}
	if s.nIn > 0 {
		cp := s.capture.Load()
		if cp != nil && *cp != nil {
			left := s.infos[s.nOut].buffers[idx]
			right := left
			if s.nIn > 1 {
				right = s.infos[s.nOut+1].buffers[idx]
			}
			if left != nil {
				block := make([]float32, s.frames*2)
				readASIOChannel(left, s.frames, s.sampleType, block, 0)
				if s.nIn > 1 && right != nil {
					readASIOChannel(right, s.frames, s.sampleType, block, 1)
				} else {
					copyStride(block, 1, 0)
				}
				select {
				case *cp <- block:
				default:
				}
			}
		}
	}
}

// copyStride copies channel src into the other channel: a mono input feeds both
// sides instead of leaving one silent.
func copyStride(block []float32, dst, src int) {
	for i := 0; i+1 < len(block); i += 2 {
		block[i+dst] = block[i+src]
	}
}

func writeASIOChannel(p unsafe.Pointer, frames int, sampleType int32, src []float32, ch int) {
	switch sampleType {
	case asioFloat64LSB:
		dst := unsafe.Slice((*float64)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i] = float64(src[i*2+ch])
		}
	case asioFloat32LSB:
		dst := unsafe.Slice((*float32)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i] = src[i*2+ch]
		}
	case asioInt16LSB:
		dst := unsafe.Slice((*int16)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i] = int16(clamp1(src[i*2+ch]) * 32767)
		}
	case asioInt24LSB:
		buf := unsafe.Slice((*byte)(p), frames*3)
		for i := 0; i < frames; i++ {
			v := int32(clamp1(src[i*2+ch]) * 8388607)
			buf[i*3] = byte(v)
			buf[i*3+1] = byte(v >> 8)
			buf[i*3+2] = byte(v >> 16)
		}
	default: // int32 LSB and the packed variants above 16 bits
		dst := unsafe.Slice((*int32)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i] = int32(clamp1(src[i*2+ch]) * 2147483647)
		}
	}
}

func silenceASIOChannel(p unsafe.Pointer, frames int, sampleType int32) {
	switch sampleType {
	case asioFloat64LSB:
		clear(unsafe.Slice((*float64)(p), frames))
	case asioFloat32LSB:
		clear(unsafe.Slice((*float32)(p), frames))
	case asioInt16LSB:
		clear(unsafe.Slice((*int16)(p), frames))
	case asioInt24LSB:
		clear(unsafe.Slice((*byte)(p), frames*3))
	default:
		clear(unsafe.Slice((*int32)(p), frames))
	}
}

func readASIOChannel(p unsafe.Pointer, frames int, sampleType int32, dst []float32, ch int) {
	switch sampleType {
	case asioFloat64LSB:
		src := unsafe.Slice((*float64)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i*2+ch] = float32(src[i])
		}
	case asioFloat32LSB:
		src := unsafe.Slice((*float32)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i*2+ch] = src[i]
		}
	case asioInt16LSB:
		src := unsafe.Slice((*int16)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i*2+ch] = float32(src[i]) / 32768
		}
	case asioInt24LSB:
		buf := unsafe.Slice((*byte)(p), frames*3)
		for i := 0; i < frames; i++ {
			v := int32(buf[i*3]) | int32(buf[i*3+1])<<8 | int32(buf[i*3+2])<<16
			if v&0x800000 != 0 {
				v |= ^0xFFFFFF
			}
			dst[i*2+ch] = float32(v) / 8388608
		}
	default:
		src := unsafe.Slice((*int32)(p), frames)
		for i := 0; i < frames; i++ {
			dst[i*2+ch] = float32(float64(src[i]) / 2147483648)
		}
	}
}

func clamp1(v float32) float32 {
	if v > 1 {
		return 1
	}
	if v < -1 {
		return -1
	}
	return v
}

// openASIOSession opens (or joins) the driver. wantOut and wantIn are channel
// counts; a session already running with a different layout is refused rather
// than torn down under a playing transport.
func openASIOSession(name string, sr, wantOut, wantIn int) (*asioSession, error) {
	asioMu.Lock()
	defer asioMu.Unlock()

	if s := asioCurrent; s != nil {
		if s.sr == sr && s.nOut == wantOut && s.nIn == wantIn && s.name == name {
			s.refs++
			return s, nil
		}
		if s.running.Load() {
			return nil, fmt.Errorf("audio: ASIO driver %q is playing; stop it before changing the channel layout", s.name)
		}
		s.closeLocked()
		asioCurrent = nil
	}

	drivers := ListASIODrivers()
	if len(drivers) == 0 {
		return nil, fmt.Errorf("audio: no ASIO driver installed")
	}
	pick := drivers[0]
	if name != "" {
		found := false
		for _, d := range drivers {
			if d.Name == name {
				pick, found = d, true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("audio: ASIO driver %q is not installed", name)
		}
	}

	lib, err := loadASIOLibrary(pick.DLL)
	if err != nil {
		return nil, err
	}
	var info asioDriverInfo
	if r, _, _ := lib.init.Call(uintptr(unsafe.Pointer(&info))); int32(r) != aseOK {
		return nil, fmt.Errorf("audio: ASIOInit(%s) failed: %s", pick.Name, asioErrText(&info))
	}

	var nIn, nOut int32
	if r, _, _ := lib.getChannels.Call(uintptr(unsafe.Pointer(&nIn)), uintptr(unsafe.Pointer(&nOut))); int32(r) != aseOK {
		lib.exit.Call()
		return nil, fmt.Errorf("audio: ASIOGetChannels(%s) failed", pick.Name)
	}
	if wantOut > int(nOut) {
		wantOut = int(nOut)
	}
	if wantIn > int(nIn) {
		wantIn = int(nIn)
	}

	var minBuf, maxBuf, prefBuf, gran int32
	if r, _, _ := lib.getBufferSize.Call(
		uintptr(unsafe.Pointer(&minBuf)),
		uintptr(unsafe.Pointer(&maxBuf)),
		uintptr(unsafe.Pointer(&prefBuf)),
		uintptr(unsafe.Pointer(&gran))); int32(r) != aseOK {
		prefBuf = 512
	}

	rate := float64(sr)
	if r, _, _ := lib.canSampleRate.Call(uintptr(unsafe.Pointer(&rate))); int32(r) != aseOK {
		var current float64
		lib.getSampleRate.Call(uintptr(unsafe.Pointer(&current)))
		lib.exit.Call()
		return nil, fmt.Errorf("audio: ASIO driver %q cannot run at %d Hz (it has %d)", pick.Name, sr, int(current))
	}
	if r, _, _ := lib.setSampleRate.Call(uintptr(unsafe.Pointer(&rate))); int32(r) != aseOK {
		lib.exit.Call()
		return nil, fmt.Errorf("audio: ASIOSetSampleRate(%s, %d) failed", pick.Name, sr)
	}

	s := &asioSession{
		lib:     lib,
		name:    pick.Name,
		sr:      sr,
		frames:  int(prefBuf),
		nOut:    wantOut,
		nIn:     wantIn,
		scratch: make([]float32, int(prefBuf)*2),
	}
	s.infos = make([]asioBufferInfo, 0, wantOut+wantIn)
	for ch := 0; ch < wantOut; ch++ {
		s.infos = append(s.infos, asioBufferInfo{isInput: 0, channelNum: int32(ch)})
	}
	for ch := 0; ch < wantIn; ch++ {
		s.infos = append(s.infos, asioBufferInfo{isInput: 1, channelNum: int32(ch)})
	}

	// The sample type is per channel; the first output channel speaks for the
	// pair, which is true of every driver that exposes a stereo pair.
	s.sampleType = asioFloat64LSB
	if wantOut > 0 {
		ci := asioChannelInfo{channel: 0, isInput: 0}
		if r, _, _ := lib.getChannelInfo.Call(uintptr(unsafe.Pointer(&ci))); int32(r) == aseOK {
			s.sampleType = ci.sampleType
		}
	}

	cbs := asioCallbacks{bufferSwitch: asioCB}
	var cbBuf asioCallbacks // ASIOCallbacks is passed by pointer; a local copy keeps the GC's view stable
	cbBuf = cbs
	if r, _, _ := lib.createBuffers.Call(
		uintptr(unsafe.Pointer(&s.infos[0])),
		uintptr(len(s.infos)),
		uintptr(s.frames),
		uintptr(unsafe.Pointer(&cbBuf))); int32(r) != aseOK {
		lib.exit.Call()
		return nil, fmt.Errorf("audio: ASIOCreateBuffers(%s, %d frames) failed", pick.Name, s.frames)
	}

	var latIn, latOut int32
	if r, _, _ := lib.getLatencies.Call(uintptr(unsafe.Pointer(&latIn)), uintptr(unsafe.Pointer(&latOut))); int32(r) == aseOK {
		s.latencyIn = int(latIn)
		s.latencyOut = int(latOut)
	}

	s.refs = 1
	asioCurrent = s
	asioLive.Store(s)
	return s, nil
}

func asioErrText(info *asioDriverInfo) string {
	b := info.errorMessage[:]
	for i, c := range b {
		if c == 0 {
			b = b[:i]
			break
		}
	}
	return string(b)
}

// start begins the driver's callback stream.
func (s *asioSession) start() error {
	if s.running.Load() {
		return nil
	}
	if r, _, _ := s.lib.start.Call(); int32(r) != aseOK {
		return fmt.Errorf("audio: ASIOStart(%s) failed", s.name)
	}
	s.running.Store(true)
	return nil
}

func (s *asioSession) stop() {
	if !s.running.Load() {
		return
	}
	s.lib.stop.Call()
	s.running.Store(false)
}

// release drops one reference and closes the driver when the last owner lets go.
func (s *asioSession) release() {
	asioMu.Lock()
	defer asioMu.Unlock()
	s.refs--
	if s.refs > 0 {
		return
	}
	if asioCurrent == s {
		s.closeLocked()
		asioCurrent = nil
		asioLive.Store(nil)
	}
}

func (s *asioSession) closeLocked() {
	s.stop()
	s.lib.disposeBuffers.Call()
	s.lib.exit.Call()
	s.render.Store(nil)
	s.capture.Store(nil)
}

// ControlPanel opens the driver's own settings window, which is where buffer
// size and clock source are actually changed for most interfaces.
func (s *asioSession) ControlPanel() error {
	if s == nil || s.lib.controlPanel == nil {
		return fmt.Errorf("audio: no ASIO driver open")
	}
	if r, _, _ := s.lib.controlPanel.Call(); int32(r) != aseOK {
		return fmt.Errorf("audio: the driver refused to open its control panel")
	}
	return nil
}
