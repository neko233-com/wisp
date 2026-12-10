//go:build !windows

package audio

// Wisp ships a Windows device layer today. Other platforms still build, list
// nothing, and fail to open with the named error, so a project and its tests
// never depend on a device existing.

func ListInputs() []InputDevice { return nil }

func OpenInput(id, sr int) (Input, error) { return nil, ErrNoInputDevice }

func ListMIDIInputs() []MIDIDevice { return nil }

func OpenMIDIInput(id int, fn func(MIDIEvent)) (MIDIInput, error) { return nil, ErrNoMIDIDevice }
