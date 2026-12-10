//go:build windows

package audio

// WASAPI, called through its COM vtable slots. Two things live here: the
// endpoint enumeration the CLI and the inspector show, and the stream object
// that owns an IAudioClient plus its render or capture service.
//
// The shared engine is used, not exclusive mode. Exclusive mode needs the
// endpoint's exact mix format and locks other apps out of the device; shared
// mode with an event callback still gets a 10-20 ms buffer, which is three times
// better than waveOut, without the format negotiation cliff.

import (
	"fmt"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	eRender  = 0
	eCapture = 1
	eConsole = 0
	// stgmRead is STGM_READ, the access mode OpenPropertyStore accepts.
	stgmRead = 0
	// deviceStateActive filters out unplugged and disabled endpoints.
	deviceStateActive = 1
	// audioClientShared is AUDCLNT_SHAREMODE_SHARED.
	audioClientShared = 0
	// streamFlagsEventCallback makes the engine signal the event instead of the
	// client polling: the pump sleeps until there is a block to fill.
	streamFlagsEventCallback = 0x00040000
	// streamFlagsNoPersist keeps the session out of the per-app volume mixer
	// history, which is what a DAW wants: no stale entries after a crash.
	streamFlagsNoPersist = 0x00080000
	// bufferFlagsSilent is AUDCLNT_BUFFERFLAGS_SILENT: the captured block is
	// silence, not a gap, and must not be reused from the previous one.
	bufferFlagsSilent = 0x2
	// wasapiDefaultBufferMs is the shared-mode buffer Wisp asks for. Twenty
	// milliseconds survives a GC pause without underrunning; a smaller request
	// only moves the failure from "a little late" to "a click".
	wasapiDefaultBufferMs = 20
)

// endpoint is one render or capture device as Windows lists it.
type endpoint struct {
	id      string
	name    string
	def     bool
	flow    int
	index   int
	valid   bool
}

// listEndpoints enumerates the active endpoints of one flow, marking the
// console default. An error means WASAPI itself is unavailable, which the
// caller treats as "use waveOut".
func listEndpoints(flow int) ([]endpoint, error) {
	comInit()
	enum, err := newEnumerator()
	if err != nil {
		return nil, err
	}
	defer comRelease(enum)

	var defID string
	{
		var p uintptr
		if h := comCall(enum, 4, uintptr(flow), uintptr(eConsole), uintptr(unsafe.Pointer(&p))); int32(h) >= 0 && p != 0 {
			defID = deviceID(p)
			comRelease(p)
		}
	}

	var coll uintptr
	if h := comCall(enum, 3, uintptr(flow), uintptr(deviceStateActive), uintptr(unsafe.Pointer(&coll))); int32(h) < 0 || coll == 0 {
		return nil, hresErr("IMMDeviceEnumerator.EnumAudioEndpoints", h)
	}
	defer comRelease(coll)

	var count uint32
	if h := comCall(coll, 3, uintptr(unsafe.Pointer(&count))); int32(h) < 0 {
		return nil, hresErr("IMMDeviceCollection.GetCount", h)
	}
	out := make([]endpoint, 0, count)
	for i := uint32(0); i < count; i++ {
		var dev uintptr
		if h := comCall(coll, 4, uintptr(i), uintptr(unsafe.Pointer(&dev))); int32(h) < 0 || dev == 0 {
			continue
		}
		ep := endpoint{flow: flow, index: int(i), valid: true}
		ep.id = deviceID(dev)
		ep.def = ep.id != "" && ep.id == defID
		ep.name = deviceName(dev)
		if ep.name == "" {
			ep.name = fmt.Sprintf("audio endpoint %d", i)
		}
		comRelease(dev)
		out = append(out, ep)
	}
	return out, nil
}

func newEnumerator() (uintptr, error) {
	var p uintptr
	h, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidMMDeviceEnumerator)),
		0,
		clsidCtxAll,
		uintptr(unsafe.Pointer(&iidIMMDeviceEnumerator)),
		uintptr(unsafe.Pointer(&p)),
	)
	if int32(h) < 0 || p == 0 {
		return 0, hresErr("CoCreateInstance(MMDeviceEnumerator)", h)
	}
	return p, nil
}

// deviceID reads the endpoint's stable id string.
func deviceID(dev uintptr) string {
	var p uintptr
	if h := comCall(dev, 5, uintptr(unsafe.Pointer(&p))); int32(h) < 0 || p == 0 {
		return ""
	}
	defer freeCoTaskMem(p)
	return syscall.UTF16ToString(utf16At(p))
}

// deviceName reads PKEY_Device_FriendlyName through the device's property store.
func deviceName(dev uintptr) string {
	var store uintptr
	if h := comCall(dev, 4, uintptr(stgmRead), uintptr(unsafe.Pointer(&store))); int32(h) < 0 || store == 0 {
		return ""
	}
	defer comRelease(store)
	var pv propVariant
	if h := comCall(store, 5, uintptr(unsafe.Pointer(&pkeyFriendlyName)), uintptr(unsafe.Pointer(&pv))); int32(h) < 0 {
		return ""
	}
	return pv.asString()
}

// openAudioClient activates IAudioClient on one endpoint. id < 0 means the
// console default. The returned pointer owns a live reference.
func openAudioClient(flow, id int) (uintptr, error) {
	comInit()
	enum, err := newEnumerator()
	if err != nil {
		return 0, err
	}
	defer comRelease(enum)

	var dev uintptr
	if id < 0 {
		if h := comCall(enum, 4, uintptr(flow), uintptr(eConsole), uintptr(unsafe.Pointer(&dev))); int32(h) < 0 || dev == 0 {
			return 0, hresErr("IMMDeviceEnumerator.GetDefaultAudioEndpoint", h)
		}
	} else {
		var coll uintptr
		if h := comCall(enum, 3, uintptr(flow), uintptr(deviceStateActive), uintptr(unsafe.Pointer(&coll))); int32(h) < 0 || coll == 0 {
			return 0, hresErr("IMMDeviceEnumerator.EnumAudioEndpoints", h)
		}
		defer comRelease(coll)
		var count uint32
		comCall(coll, 3, uintptr(unsafe.Pointer(&count)))
		if uint32(id) >= count {
			return 0, fmt.Errorf("audio: endpoint %d of %d does not exist", id, count)
		}
		if h := comCall(coll, 4, uintptr(id), uintptr(unsafe.Pointer(&dev))); int32(h) < 0 || dev == 0 {
			return 0, hresErr("IMMDeviceCollection.Item", h)
		}
	}
	defer comRelease(dev)

	var client uintptr
	h := comCall(dev, 3,
		uintptr(unsafe.Pointer(&iidIAudioClient)),
		clsidCtxAll,
		0,
		uintptr(unsafe.Pointer(&client)))
	if int32(h) < 0 || client == 0 {
		return 0, hresErr("IMMDevice.Activate(IAudioClient)", h)
	}
	return client, nil
}

// wasapiStream is an initialised IAudioClient plus whichever service it needs.
// One stream is either render or capture, never both: that keeps the pump loop
// free of mode branches on the audio thread.
type wasapiStream struct {
	client    uintptr
	service   uintptr // IAudioRenderClient or IAudioCaptureClient
	event     uintptr
	bufFrames int
	// latencyFrames is IAudioClient::GetStreamLatency in frames: the engine's
	// own buffering on top of the client buffer.
	latencyFrames int
	// format is the sample layout the client accepted.
	format sampleLayout
	// rate and channels are the device's, which can differ from the project's:
	// the shared engine refuses a rate other than its own.
	rate     int
	channels int
	// rs converts the project rate to the device rate. It is nil when they match.
	rs *Resampler
	// stage holds converted project audio on its way to the device (render) or
	// the way back (capture).
	stage []float32
	// engineRate is the project rate. Queued frames are counted in device frames
	// and reported in project frames, or the latency readout would be off by the
	// resampling ratio.
	engineRate int
}

// sampleLayout is how many bits per sample and what they mean.
type sampleLayout int

const (
	layoutFloat32 sampleLayout = iota
	layoutPCM16
	layoutPCM32
)

// initStream initialises the client for sr and starts its event-driven engine.
// bufferMs is the total client buffer; zero takes the default.
func initStream(client uintptr, sr int, capture bool, bufferMs int) (*wasapiStream, error) {
	if bufferMs <= 0 {
		bufferMs = wasapiDefaultBufferMs
	}
	s := &wasapiStream{client: client, rate: sr, channels: 2, format: layoutFloat32, engineRate: sr}
	hnsBuffer := int64(bufferMs) * 10000 // 100 ns units
	flags := uintptr(streamFlagsEventCallback | streamFlagsNoPersist)

	tryFormat := func(f waveFormat) uintptr {
		return comCall(client, 3,
			uintptr(audioClientShared),
			flags,
			uintptr(hnsBuffer),
			0,
			uintptr(unsafe.Pointer(&f.b[0])),
			0)
	}

	// First the project's own rate in the two layouts every endpoint accepts.
	// When that fails the device is at another rate and the shared engine will
	// not convert for us, so the client is opened at the device's mix format and
	// the resampler bridges the two.
	ok := false
	if h := tryFormat(formatFloat(sr)); int32(h) >= 0 {
		ok = true
	} else if h := tryFormat(formatPCM16(sr)); int32(h) >= 0 {
		s.format = layoutPCM16
		ok = true
	}
	if !ok {
		if err := s.initAtMixFormat(hnsBuffer, flags, sr); err != nil {
			return nil, err
		}
	}

	var frames uint32
	if h := comCall(client, 4, uintptr(unsafe.Pointer(&frames))); int32(h) < 0 || frames == 0 {
		return nil, hresErr("IAudioClient.GetBufferSize", h)
	}
	s.bufFrames = int(frames)

	var latency int64
	if h := comCall(client, 5, uintptr(unsafe.Pointer(&latency))); int32(h) >= 0 && latency > 0 {
		s.latencyFrames = int(latency * int64(s.rate) / 10_000_000)
	}

	ev, err := newEvent()
	if err != nil {
		return nil, err
	}
	s.event = ev
	if h := comCall(client, 13, ev); int32(h) < 0 {
		closeHandle(ev)
		return nil, hresErr("IAudioClient.SetEventHandle", h)
	}

	svc := &iidIAudioRenderClient
	if capture {
		svc = &iidIAudioCaptureClient
	}
	var service uintptr
	if h := comCall(client, 14, uintptr(unsafe.Pointer(svc)), uintptr(unsafe.Pointer(&service))); int32(h) < 0 || service == 0 {
		closeHandle(ev)
		return nil, hresErr("IAudioClient.GetService", h)
	}
	s.service = service
	return s, nil
}

// initAtMixFormat opens the client at whatever the engine runs at. This is the
// path a 44.1 kHz virtual cable takes when the project is at 48 kHz.
func (s *wasapiStream) initAtMixFormat(hnsBuffer int64, flags uintptr, sr int) error {
	var p uintptr
	if h := comCall(s.client, 8, uintptr(unsafe.Pointer(&p))); int32(h) < 0 || p == 0 {
		return hresErr("IAudioClient.GetMixFormat", h)
	}
	defer freeCoTaskMem(p)
	// The pointer is a WAVEFORMATEX*, 18 bytes for a plain format and 40 for the
	// extensible one. Reading it through the byte layout is what keeps the field
	// offsets right (see waveFormat in com_windows.go).
	mix := (*waveFormat)(unsafeAt(p))
	s.rate = mix.rate()
	s.channels = mix.channels()
	if s.channels < 1 {
		s.channels = 1
	}
	// A mix format Wisp cannot write is a device to leave alone: waveOut is the
	// honest fallback rather than a guess at 24-bit packing.
	sub := mix.sub()
	switch {
	case mix.tag() == waveFormatFloat && mix.bits() == 32:
		s.format = layoutFloat32
	case mix.tag() == waveFormatPCM && mix.bits() == 16:
		s.format = layoutPCM16
	case mix.tag() == waveFormatPCM && mix.bits() == 32:
		s.format = layoutPCM32
	case mix.tag() == waveFormatTagExt && sub == subFormatFloat && mix.bits() == 32:
		s.format = layoutFloat32
	case mix.tag() == waveFormatTagExt && sub == subFormatPCM && mix.bits() == 16:
		s.format = layoutPCM16
	case mix.tag() == waveFormatTagExt && sub == subFormatPCM && mix.bits() == 32:
		s.format = layoutPCM32
	default:
		return fmt.Errorf("audio: the device mix format (tag 0x%04X, sub %08X, %d bit, %d ch) is not one Wisp writes",
			mix.tag(), sub.Data1, mix.bits(), mix.channels())
	}
	if h := comCall(s.client, 3,
		uintptr(audioClientShared),
		flags,
		uintptr(hnsBuffer),
		0,
		p,
		0); int32(h) < 0 {
		return hresErr("IAudioClient.Initialize(mix format)", h)
	}
	s.rs = NewResampler(sr, s.rate)
	return nil
}

// writeBlock converts interleaved stereo float32 into the device's layout and
// channel count. Channels beyond the first two stay silent instead of echoing
// the mix into a surround pair.
func (s *wasapiStream) writeBlock(data *byte, frames int, src []float32) {
	ch := s.channels
	if ch < 1 {
		ch = 2
	}
	switch s.format {
	case layoutFloat32:
		dst := unsafe.Slice((*float32)(unsafe.Pointer(data)), frames*ch)
		clear(dst)
		for i := 0; i < frames; i++ {
			dst[i*ch] = clamp1(src[i*2])
			if ch > 1 {
				dst[i*ch+1] = clamp1(src[i*2+1])
			}
		}
	case layoutPCM16:
		dst := unsafe.Slice((*int16)(unsafe.Pointer(data)), frames*ch)
		clear(dst)
		for i := 0; i < frames; i++ {
			dst[i*ch] = int16(clamp1(src[i*2]) * 32767)
			if ch > 1 {
				dst[i*ch+1] = int16(clamp1(src[i*2+1]) * 32767)
			}
		}
	case layoutPCM32:
		dst := unsafe.Slice((*int32)(unsafe.Pointer(data)), frames*ch)
		clear(dst)
		for i := 0; i < frames; i++ {
			dst[i*ch] = int32(clamp1(src[i*2]) * 2147483647)
			if ch > 1 {
				dst[i*ch+1] = int32(clamp1(src[i*2+1]) * 2147483647)
			}
		}
	}
}

// readBlock converts a captured device block into stereo float32 at the device
// rate. A mono endpoint feeds both sides.
func (s *wasapiStream) readBlock(data *byte, frames int) []float32 {
	ch := s.channels
	if ch < 1 {
		ch = 1
	}
	out := make([]float32, frames*2)
	switch s.format {
	case layoutFloat32:
		src := unsafe.Slice((*float32)(unsafe.Pointer(data)), frames*ch)
		if ch == 1 {
			for i := 0; i < frames; i++ {
				out[i*2] = src[i]
				out[i*2+1] = src[i]
			}
		} else {
			for i := 0; i < frames; i++ {
				out[i*2] = src[i*ch]
				out[i*2+1] = src[i*ch+1]
			}
		}
	case layoutPCM16:
		src := unsafe.Slice((*int16)(unsafe.Pointer(data)), frames*ch)
		if ch == 1 {
			for i := 0; i < frames; i++ {
				v := float32(src[i]) / 32768
				out[i*2], out[i*2+1] = v, v
			}
		} else {
			for i := 0; i < frames; i++ {
				out[i*2] = float32(src[i*ch]) / 32768
				out[i*2+1] = float32(src[i*ch+1]) / 32768
			}
		}
	case layoutPCM32:
		src := unsafe.Slice((*int32)(unsafe.Pointer(data)), frames*ch)
		if ch == 1 {
			for i := 0; i < frames; i++ {
				v := float32(float64(src[i]) / 2147483648)
				out[i*2], out[i*2+1] = v, v
			}
		} else {
			for i := 0; i < frames; i++ {
				out[i*2] = float32(float64(src[i*ch]) / 2147483648)
				out[i*2+1] = float32(float64(src[i*ch+1]) / 2147483648)
			}
		}
	}
	return out
}

func (s *wasapiStream) start() error {
	if h := comCall(s.client, 10); int32(h) < 0 {
		return hresErr("IAudioClient.Start", h)
	}
	return nil
}

func (s *wasapiStream) stopAndClose() {
	if s.client != 0 {
		comCall(s.client, 11) // Stop
		comCall(s.client, 12) // Reset
	}
	comRelease(s.service)
	comRelease(s.client)
	closeHandle(s.event)
	s.client, s.service, s.event = 0, 0, 0
}

// padding is how many frames the engine holds but has not played.
func (s *wasapiStream) padding() int {
	var p uint32
	if h := comCall(s.client, 6, uintptr(unsafe.Pointer(&p))); int32(h) < 0 {
		return 0
	}
	return int(p)
}

// queuedFrames is the true unplayed amount: what the engine holds plus its own
// stream latency. This is the number the inspector's "out" readout shows, and it
// is expressed in project frames so a 44.1 kHz device reports the same
// milliseconds a 48 kHz one would.
func (s *wasapiStream) queuedFrames() int {
	total := s.padding() + s.latencyFrames
	if s.rate > 0 && s.engineRate > 0 && s.rate != s.engineRate {
		total = total * s.engineRate / s.rate
	}
	return total
}

// renderLoop fills the client buffer until stop is set. It waits on the
// engine's event, so it consumes no CPU while the device is idle.
func (s *wasapiStream) renderLoop(stop *atomic.Bool, render func([]float32, int), errFn func(error)) {
	var src, dst []float32
	var lastErr time.Time
	for !stop.Load() {
		if !waitEvent(s.event, 200) {
			continue
		}
		pad := s.padding()
		avail := s.bufFrames - pad
		if avail <= 0 {
			continue
		}
		var data *byte
		if h := comCall(s.service, 3, uintptr(avail), uintptr(unsafe.Pointer(&data))); int32(h) < 0 || data == nil {
			if time.Since(lastErr) > time.Second {
				lastErr = time.Now()
				if errFn != nil {
					errFn(hresErr("IAudioRenderClient.GetBuffer", h))
				}
			}
			continue
		}
		if s.rs == nil {
			if cap(dst) < avail*2 {
				dst = make([]float32, avail*2)
			}
			dst = dst[:avail*2]
			clear(dst)
			render(dst, avail)
		} else {
			// Render enough project frames to cover the device block, then
			// convert. The two extra frames give the interpolator its right
			// neighbour at the end of the block.
			need := int(float64(avail)*s.rs.ratio) + 2
			if cap(src) < need*2 {
				src = make([]float32, need*2)
			}
			src = src[:need*2]
			clear(src)
			render(src, need)
			s.rs.Write(src)
			if cap(dst) < avail*2 {
				dst = make([]float32, avail*2)
			}
			dst = dst[:avail*2]
			n := s.rs.Read(dst)
			if n < avail {
				clear(dst[n*2:])
			}
		}
		s.writeBlock(data, avail, dst)
		comCall(s.service, 4, uintptr(avail), 0)
	}
}
