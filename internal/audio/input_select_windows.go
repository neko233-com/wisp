//go:build windows

package audio

// Device discovery for both halves of the Windows audio stack. WASAPI is
// preferred and listed first; waveIn stays available because a machine can
// enumerate a capture endpoint that WASAPI refuses to open (a remote-desktop
// virtual driver is the usual culprit), and a take with the older API still
// beats a take that fails.

import "fmt"

// asioIDBase keeps the ASIO entry clear of both the WASAPI indexes and the
// waveIn numbers. There is one ASIO capture entry per machine, because a driver
// exposes all of its inputs as one device.
const asioIDBase = 2000

// ListInputs returns capture endpoints: WASAPI endpoints by index, then the
// legacy waveIn devices at waveInIDBase, then the single ASIO entry. The system
// default is flagged, and passing -1 to OpenInput selects it.
func ListInputs() []InputDevice {
	out := make([]InputDevice, 0, 8)
	if eps, err := listEndpoints(eCapture); err == nil {
		for _, ep := range eps {
			out = append(out, InputDevice{ID: ep.index, Name: ep.name, Channels: 2, Default: ep.def})
		}
	}
	for _, d := range listWaveInInputs() {
		d.ID += waveInIDBase
		d.Default = false
		out = append(out, d)
	}
	if ds := ListASIODrivers(); len(ds) > 0 {
		out = append(out, InputDevice{ID: asioIDBase, Name: "ASIO · " + ds[0].Name, Channels: 2})
	}
	return out
}

// OpenInput opens a capture endpoint. A WASAPI failure falls back to waveIn
// instead of failing the take: the two stack on the same hardware and only one
// of them needs to work.
func OpenInput(id, sr int) (Input, error) {
	if sr <= 0 {
		sr = 48000
	}
	if id >= asioIDBase {
		return openASIOInput(sr)
	}
	if id >= waveInIDBase {
		return openWaveInInput(id-waveInIDBase, sr)
	}
	if id >= 0 {
		return openWASAPIInput(id, sr)
	}
	in, wasapiErr := openWASAPIInput(-1, sr)
	if wasapiErr == nil {
		return in, nil
	}
	in, waveErr := openWaveInInput(-1, sr)
	if waveErr == nil {
		return in, nil
	}
	return nil, fmt.Errorf("wisp: no usable input device (WASAPI: %v; waveIn: %v)", wasapiErr, waveErr)
}
