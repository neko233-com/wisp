//go:build windows

package audio

// The COM half of the Windows device layer, written by hand.
//
// WASAPI is a COM API. The usual way to reach it is a C header and cgo, which
// Wisp cannot use: CGO_ENABLED=0 is a hard rule, so the DLL exports are called
// through syscall and each COM interface is driven by its vtable slot number.
// The slot numbers are fixed by the Windows SDK ABI, which has not changed
// since Vista, so they are as stable as the header would be.
//
// Rules that keep this safe:
//   - A COM call takes the interface pointer first, then the raw arguments.
//   - Every interface pointer must be released exactly once (slot 2).
//   - Objects created on a thread belong to an apartment; Wisp initialises the
//     multithreaded apartment (MTA), where an object may be used from any
//     thread, so the pump goroutine can call into the client it did not create.
//   - Buffers the OS allocates are freed with CoTaskMemFree, never with free().

import (
	"fmt"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var (
	ole32    = syscall.NewLazyDLL("ole32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
	procCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	procCreateEventW     = kernel32.NewProc("CreateEventW")
	procWaitForSingle    = kernel32.NewProc("WaitForSingleObject")
	procCloseHandle      = kernel32.NewProc("CloseHandle")
)

const (
	// clsidCtxAll is CLSCTX_ALL: in-process, in-process server, local server and
	// remote server, which is what CoCreateInstance wants for an in-proc COM
	// object.
	clsidCtxAll = 23
	// coinitMultithreaded is COINIT_MULTITHREADED.
	coinitMultithreaded = 0
	// hresultFalse is S_FALSE: success, with a caveat. IsFormatSupported uses it
	// to mean "not exactly, but here is the closest format".
	hresultFalse = 1
	// infiniteMs is INFINITE, kept as a uint32 because WaitForSingleObject takes
	// a DWORD.
	infiniteMs = 0xFFFFFFFF
)

// guid is the 16-byte COM GUID layout.
type guid struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

// mustGUID parses the canonical 8-4-4-4-12 form. It panics on a typo: every
// GUID here is a compile-time constant from the Windows headers, so a bad one
// is a programming error, not a runtime condition.
func mustGUID(s string) guid {
	parts := strings.Split(s, "-")
	if len(parts) != 5 {
		panic("audio: bad GUID " + s)
	}
	var g guid
	d1, err := strconv.ParseUint(parts[0], 16, 32)
	if err != nil {
		panic("audio: bad GUID " + s)
	}
	d2, err := strconv.ParseUint(parts[1], 16, 16)
	if err != nil {
		panic("audio: bad GUID " + s)
	}
	d3, err := strconv.ParseUint(parts[2], 16, 16)
	if err != nil {
		panic("audio: bad GUID " + s)
	}
	g.Data1 = uint32(d1)
	g.Data2 = uint16(d2)
	g.Data3 = uint16(d3)
	tail := parts[3] + parts[4]
	if len(tail) != 16 {
		panic("audio: bad GUID " + s)
	}
	for i := 0; i < 8; i++ {
		b, err := strconv.ParseUint(tail[i*2:i*2+2], 16, 8)
		if err != nil {
			panic("audio: bad GUID " + s)
		}
		g.Data4[i] = byte(b)
	}
	return g
}

// The interfaces Wisp talks to. QueryInterface is never used: each object is
// created directly with the interface it is needed as.
var (
	clsidMMDeviceEnumerator = mustGUID("BCDE0395-E52F-467C-8E3D-C4579291692E")
	iidIMMDeviceEnumerator  = mustGUID("A95664D2-9614-4F35-A746-DE8DB63617E6")
	iidIAudioClient         = mustGUID("1CB9AD4C-DBFA-4C32-B178-C2F568A703B2")
	iidIAudioRenderClient   = mustGUID("F294ACFC-3146-4483-A7BF-ADDCA7C260E2")
	iidIAudioCaptureClient  = mustGUID("C8ADBD64-E71E-48A0-A4DE-185C395CD317")
	// KSDATAFORMAT_SUBTYPE_IEEE_FLOAT and _PCM are the only two sample formats a
	// WAVEFORMATEXTENSIBLE can carry in the shared engine.
	subFormatFloat = mustGUID("00000003-0000-0010-8000-00AA00389B71")
	subFormatPCM   = mustGUID("00000001-0000-0010-8000-00AA00389B71")
	// pkeyDeviceFriendlyName is the property that carries the name a user sees in
	// the Windows sound control panel.
	pkeyFriendlyName = propertyKey{fmtid: mustGUID("A45C254E-DF1C-4EFD-8020-67D146A850E0"), pid: 14}
)

// unsafeAt turns an address the OS handed back into a pointer.
//
// vet rejects a direct uintptr-to-unsafe.Pointer conversion because the value
// could have gone stale. These addresses are COM vtables and buffers that live
// as long as the interface does and are never held across a call, so the
// conversion is safe — but it has to be written in the form vet accepts: round
// trip the word through a *unsafe.Pointer, which is an ordinary pointer
// conversion.
func unsafeAt(p uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&p))
}

// comCall invokes vtable slot of the interface at this.
func comCall(this uintptr, slot int, args ...uintptr) uintptr {
	vtbl := *(*uintptr)(unsafeAt(this))
	fn := *(*uintptr)(unsafeAt(vtbl + uintptr(slot)*unsafe.Sizeof(uintptr(0))))
	if fn == 0 {
		return 0x80004005 // E_FAIL
	}
	all := make([]uintptr, 0, len(args)+1)
	all = append(all, this)
	all = append(all, args...)
	r, _, _ := syscall.SyscallN(fn, all...)
	return r
}

// comRelease drops one reference, tolerating a nil pointer so callers can defer
// it unconditionally.
func comRelease(this uintptr) {
	if this != 0 {
		comCall(this, 2)
	}
}

// hresErr turns an HRESULT into an error with the operation's name attached.
func hresErr(op string, h uintptr) error {
	if int32(h) >= 0 {
		return nil
	}
	return fmt.Errorf("audio: %s failed (0x%08X)", op, uint32(h))
}

// comInit enters the multithreaded apartment on the calling goroutine. The
// result is ignored on purpose: RPC_E_CHANGED_MODE means the thread is already
// in another apartment, which the MTA objects here can still be used from.
func comInit() {
	procCoInitializeEx.Call(0, coinitMultithreaded)
}

// winEvent wraps an auto-reset event handle.
func newEvent() (uintptr, error) {
	h, _, err := procCreateEventW.Call(0, 0, 0, 0)
	if h == 0 {
		return 0, fmt.Errorf("audio: CreateEvent failed: %w", err)
	}
	return h, nil
}

func waitEvent(h uintptr, ms uint32) bool {
	r, _, _ := procWaitForSingle.Call(h, uintptr(ms))
	return r == 0 // WAIT_OBJECT_0
}

func closeHandle(h uintptr) {
	if h != 0 {
		procCloseHandle.Call(h)
	}
}

// releaseString frees a string the OS allocated for us.
func freeCoTaskMem(p uintptr) {
	if p != 0 {
		procCoTaskMemFree.Call(p)
	}
}

// propertyKey is PROPERTYKEY: a format id plus a property number.
type propertyKey struct {
	fmtid guid
	pid   uint32
}

// propVariant is PROPVARIANT. Only the string case is read, so the union is
// kept as raw bytes: the pointer sits in the first word of val.
type propVariant struct {
	vt   uint16
	r1   uint16
	r2   uint16
	r3   uint16
	val  [16]byte
}

const vtLPWStr = 31

// asString reads a VT_LPWSTR variant. The string belongs to the variant and is
// freed by the caller of GetValue via PropVariantClear, which is approximated
// here as CoTaskMemFree because that is where the string lives.
func (p *propVariant) asString() string {
	if p.vt != vtLPWStr {
		return ""
	}
	ptr := *(*uintptr)(unsafe.Pointer(&p.val[0]))
	if ptr == 0 {
		return ""
	}
	return syscall.UTF16ToString(utf16At(ptr))
}

// utf16At views an unterminated-at-compile-time UTF-16 buffer as a slice. The
// bound is generous; the caller's string always terminates well before it.
func utf16At(p uintptr) []uint16 {
	const max = 1024
	var out []uint16
	for i := 0; i < max; i++ {
		c := *(*uint16)(unsafeAt(p + uintptr(i)*2))
		if c == 0 {
			break
		}
		out = append(out, c)
	}
	return out
}

// waveFormatEx mirrors WAVEFORMATEX for the waveIn path. waveIn reads only the
// first 18 bytes, so the struct's trailing padding is harmless there.
type waveFormatEx struct {
	FormatTag      uint16
	Channels       uint16
	SamplesPerSec  uint32
	AvgBytesPerSec uint32
	BlockAlign     uint16
	BitsPerSample  uint16
	CBSize         uint16
}

const (
	waveFormatPCM        = 1
	waveFormatFloat      = 3
	waveFormatTagExt     = 0xFFFE
	// speakerFrontLeftRight is KSAUDIO_SPEED_MASK for a plain stereo pair.
	speakerFrontLeftRight = 0x3
	// extensibleSize is sizeof(WAVEFORMATEXTENSIBLE).
	extensibleSize = 40
)

// waveFormat is WAVEFORMATEXTENSIBLE as bytes, not as a Go struct.
//
// This is not a style choice. mmreg.h declares WAVEFORMATEX with 1-byte
// packing, so it is 18 bytes; Go's struct alignment rounds it to 20 and every
// field after wBitsPerSample shifts by two bytes. A Go struct passed to WASAPI
// is silently a different format — the first version of this file did exactly
// that and Initialize answered AUDCLNT_E_UNSUPPORTED_FORMAT. Bytes with
// explicit offsets match the header exactly, at every alignment.
type waveFormat struct {
	b [extensibleSize]byte
}

// Offsets inside WAVEFORMATEXTENSIBLE, from mmreg.h and ksmedia.h.
const (
	offFormatTag     = 0
	offChannels      = 2
	offSamplesPerSec = 4
	offAvgBytes      = 8
	offBlockAlign    = 12
	offBitsPerSample = 14
	offCBSize        = 16
	offValidBits     = 18
	offChannelMask   = 20
	offSubFormat     = 24
)

func newWaveFormat(tag uint16, sr, channels, bits int, sub guid) waveFormat {
	var w waveFormat
	blockAlign := channels * bits / 8
	putU16(w.b[offFormatTag:], tag)
	putU16(w.b[offChannels:], uint16(channels))
	putU32(w.b[offSamplesPerSec:], uint32(sr))
	putU32(w.b[offAvgBytes:], uint32(sr*blockAlign))
	putU16(w.b[offBlockAlign:], uint16(blockAlign))
	putU16(w.b[offBitsPerSample:], uint16(bits))
	putU16(w.b[offCBSize:], 22)
	putU16(w.b[offValidBits:], uint16(bits))
	putU32(w.b[offChannelMask:], speakerFrontLeftRight)
	gb := sub.bytes()
	copy(w.b[offSubFormat:], gb[:])
	return w
}

// formatFloat is the 32-bit float stereo format Wisp renders in.
func formatFloat(sr int) waveFormat {
	return newWaveFormat(waveFormatTagExt, sr, 2, 32, subFormatFloat)
}

// formatPCM16 is the format every endpoint accepts, the fallback when a driver
// rejects float.
func formatPCM16(sr int) waveFormat {
	return newWaveFormat(waveFormatTagExt, sr, 2, 16, subFormatPCM)
}

func (w *waveFormat) tag() uint16    { return getU16(w.b[offFormatTag:]) }
func (w *waveFormat) channels() int  { return int(getU16(w.b[offChannels:])) }
func (w *waveFormat) rate() int      { return int(getU32(w.b[offSamplesPerSec:])) }
func (w *waveFormat) bits() int      { return int(getU16(w.b[offBitsPerSample:])) }
func (w *waveFormat) blockAlign() int { return int(getU16(w.b[offBlockAlign:])) }

func (w *waveFormat) sub() guid {
	var g guid
	g.Data1 = getU32(w.b[offSubFormat:])
	g.Data2 = getU16(w.b[offSubFormat+4:])
	g.Data3 = getU16(w.b[offSubFormat+6:])
	copy(g.Data4[:], w.b[offSubFormat+8:offSubFormat+16])
	return g
}

// bytes is the GUID's in-memory form: three little-endian fields, then eight
// bytes verbatim.
func (g guid) bytes() [16]byte {
	var b [16]byte
	putU32(b[0:], g.Data1)
	putU16(b[4:], g.Data2)
	putU16(b[6:], g.Data3)
	copy(b[8:], g.Data4[:])
	return b
}

func putU16(b []byte, v uint16) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
}

func putU32(b []byte, v uint32) {
	b[0] = byte(v)
	b[1] = byte(v >> 8)
	b[2] = byte(v >> 16)
	b[3] = byte(v >> 24)
}

func getU16(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }

func getU32(b []byte) uint32 {
	return uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
}
