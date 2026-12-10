// Package audio's input half: capture devices and MIDI ports. Both are optional
// hardware, so everything here has a named error for "this machine has none"
// and a stub for platforms where Wisp does not ship a driver yet. Nothing in
// this file reaches the render graph on its own.
package audio

import "errors"

var (
	// ErrNoInputDevice means the host exposed no audio capture endpoint.
	ErrNoInputDevice = errors.New("wisp: no audio input device")
	// ErrNoMIDIDevice means no MIDI input port could be opened.
	ErrNoMIDIDevice = errors.New("wisp: no MIDI input port")
)

// InputDevice is one capture endpoint as the OS reports it.
type InputDevice struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Channels int    `json:"channels"`
	Default  bool   `json:"default"`
}

// Input is an open capture device. Read blocks until a block is ready and
// returns interleaved stereo float32. The device owns its buffers; the caller
// must copy anything it keeps.
type Input interface {
	Name() string
	SampleRate() int
	Read() ([]float32, error)
	Stop()
}

// MIDIDevice is one MIDI input port.
type MIDIDevice struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// MIDIEvent is one channel message. Wisp listens to notes, controllers and
// pitch bend; everything else is delivered with its raw status so a caller can
// decide.
type MIDIEvent struct {
	Status byte
	Data1  byte
	Data2  byte
}

// Kind is the message type with the channel stripped.
func (e MIDIEvent) Kind() byte { return e.Status & 0xF0 }

// Channel is 0-15.
func (e MIDIEvent) Channel() int { return int(e.Status & 0x0F) }

// NoteOn reports a note-on with a non-zero velocity.
func (e MIDIEvent) NoteOn() bool { return e.Kind() == 0x90 && e.Data2 > 0 }

// NoteOff reports a note-off, including the running-status note-on with zero
// velocity that most controllers send.
func (e MIDIEvent) NoteOff() bool { return e.Kind() == 0x80 || (e.Kind() == 0x90 && e.Data2 == 0) }

// MIDIInput is an open MIDI port. The handler runs on the device's callback
// thread: it must not block.
type MIDIInput interface {
	Name() string
	Stop()
}

// ParseMIDI unpacks a short message as the platform delivers it (status in the
// low byte, then data bytes). It is exported for tests and for `midi.feed`,
// which needs the same decoding as a real port.
func ParseMIDI(raw uint32) (MIDIEvent, bool) {
	status := byte(raw & 0xFF)
	if status < 0x80 {
		return MIDIEvent{}, false
	}
	return MIDIEvent{Status: status, Data1: byte((raw >> 8) & 0x7F), Data2: byte((raw >> 16) & 0x7F)}, true
}
