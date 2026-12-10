//go:build windows

package audio

import (
	"fmt"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"
)

// MIDI input uses winmm midiIn, the same DLL as playback. The callback lists
// only plain syscalls, so it stays inside the cgo-free rule.
var (
	procMIDIInGetNumDevs = winmm.NewProc("midiInGetNumDevs")
	procMIDIInGetDevCaps = winmm.NewProc("midiInGetDevCapsW")
	procMIDIInOpen       = winmm.NewProc("midiInOpen")
	procMIDIInClose      = winmm.NewProc("midiInClose")
	procMIDIInStart      = winmm.NewProc("midiInStart")
	procMIDIInStop       = winmm.NewProc("midiInStop")
	procMIDIInReset      = winmm.NewProc("midiInReset")
	procMIDIInErrText    = winmm.NewProc("midiInGetErrorTextW")
)

const mimData = 0x3C3

type midiInCaps struct {
	ManufacturerID uint16
	ProductID      uint16
	DriverVersion  uint32
	Name           [32]uint16
}

type winMIDI struct {
	hmi  uintptr
	key  uintptr
	name string
	fn   func(MIDIEvent)
	mu   sync.Mutex
	stop atomic.Bool
	once sync.Once
}

var (
	midiMu      sync.Mutex
	midiOwners  = map[uintptr]*winMIDI{}
	midiNextKey atomic.Uintptr
)

// ListMIDIInputs enumerates MIDI ports without opening one.
func ListMIDIInputs() []MIDIDevice {
	n0, _, _ := procMIDIInGetNumDevs.Call()
	n := int(n0)
	out := make([]MIDIDevice, 0, n)
	for i := 0; i < n; i++ {
		var caps midiInCaps
		if r, _, _ := procMIDIInGetDevCaps.Call(uintptr(i), uintptr(unsafe.Pointer(&caps)), unsafe.Sizeof(caps)); r != 0 {
			continue
		}
		out = append(out, MIDIDevice{ID: i, Name: syscall.UTF16ToString(caps.Name[:]), Default: i == 0})
	}
	return out
}

// OpenMIDIInput opens port id (negative for the default) and delivers every
// short message to fn on the driver's callback thread.
func OpenMIDIInput(id int, fn func(MIDIEvent)) (MIDIInput, error) {
	devs := ListMIDIInputs()
	if len(devs) == 0 {
		return nil, ErrNoMIDIDevice
	}
	dev := uintptr(0)
	name := "default MIDI in"
	if id >= 0 && id < len(devs) {
		dev = uintptr(id)
		name = devs[id].Name
	}
	m := &winMIDI{name: name, fn: fn}
	m.key = midiNextKey.Add(1)
	cb := syscall.NewCallback(midiInCallback)
	midiMu.Lock()
	midiOwners[m.key] = m
	midiMu.Unlock()
	var hmi uintptr
	r, _, _ := procMIDIInOpen.Call(
		uintptr(unsafe.Pointer(&hmi)),
		dev,
		cb,
		m.key,
		callbackFunc,
	)
	if r != 0 {
		midiMu.Lock()
		delete(midiOwners, m.key)
		midiMu.Unlock()
		return nil, fmt.Errorf("wisp: midiInOpen: %s", midiError(r))
	}
	m.hmi = hmi
	if r, _, _ := procMIDIInStart.Call(hmi); r != 0 {
		m.Stop()
		return nil, fmt.Errorf("wisp: midiInStart: %s", midiError(r))
	}
	return m, nil
}

func midiInCallback(hmi, msg, instance, p1, p2 uintptr) uintptr {
	if msg != mimData {
		return 0
	}
	midiMu.Lock()
	m := midiOwners[instance]
	midiMu.Unlock()
	if m == nil || m.stop.Load() || m.fn == nil {
		return 0
	}
	if ev, ok := ParseMIDI(uint32(p1)); ok {
		// The driver thread must not block in a handler; a slow handler is the
		// caller's bug, but a panic here would take the process down.
		func() {
			defer func() { _ = recover() }()
			m.fn(ev)
		}()
	}
	return 0
}

func (m *winMIDI) Name() string { return m.name }

func (m *winMIDI) Stop() {
	m.once.Do(func() {
		m.stop.Store(true)
		if m.hmi != 0 {
			procMIDIInStop.Call(m.hmi)
			procMIDIInReset.Call(m.hmi)
			procMIDIInClose.Call(m.hmi)
			m.hmi = 0
		}
		midiMu.Lock()
		delete(midiOwners, m.key)
		midiMu.Unlock()
	})
}

func midiError(code uintptr) string {
	var buf [256]uint16
	if r, _, _ := procMIDIInErrText.Call(code, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))); r == 0 {
		return syscall.UTF16ToString(buf[:])
	}
	return fmt.Sprintf("code %d", code)
}
