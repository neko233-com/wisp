package session

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/neko233-com/wisp/internal/audio"
)

// LoadDeviceSettings reads the machine's input choice; the CLI needs the same
// answer the window does without opening a session.
func LoadDeviceSettings() DeviceSettings { return loadDevices() }

// audioDevices and midiPorts are package functions so device resolution has one
// place to ask, and a test can reason about the same list the UI shows.
func audioDevices() []audio.InputDevice { return audio.ListInputs() }

func midiPorts() []audio.MIDIDevice { return audio.ListMIDIInputs() }

// DeviceSettings is the per-machine input choice: which endpoint, whether the
// input is monitored, and how many bars of count-in a take gets. It is not
// project data — two people opening the same .wisp have different hardware and
// different rooms — so it lives in %AppData%\Wisp\devices.json.
type DeviceSettings struct {
	Audio   int  `json:"audio"`   // -1 means the system default
	MIDI    int  `json:"midi"`    // -1 means the first available port
	Monitor bool `json:"monitor"` // input monitoring, opt-in
	CountIn int  `json:"countIn"` // bars of click before the take
	// LatencyMs is what the interface adds between the room and the take. It is
	// subtracted from the clip start so the performance sits where it was played.
	LatencyMs int `json:"latencyMs"`
	// Backend picks the output stack: auto, asio, wasapi or waveout. Auto walks
	// them in that order and keeps the first that opens.
	Backend string `json:"backend"`
	// Output is the WASAPI render endpoint index, -1 for the console default.
	Output int `json:"output"`
}

// devicesPath is the settings file beside the agent token and the sample
// library, so everything Wisp keeps per machine is in one folder.
func devicesPath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "Wisp", "devices.json")
}

// loadDevices reads the machine settings, defaulting to the system devices.
func loadDevices() DeviceSettings {
	d := DeviceSettings{Audio: -1, MIDI: -1, Output: -1, Backend: "auto"}
	path := devicesPath()
	if path == "" {
		return d
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return d
	}
	if err := json.Unmarshal(data, &d); err != nil {
		return DeviceSettings{Audio: -1, MIDI: -1, Output: -1, Backend: "auto"}
	}
	if d.Audio < -1 {
		d.Audio = -1
	}
	if d.MIDI < -1 {
		d.MIDI = -1
	}
	if d.CountIn < 0 {
		d.CountIn = 0
	}
	if d.CountIn > 4 {
		d.CountIn = 4
	}
	if d.LatencyMs < 0 {
		d.LatencyMs = 0
	}
	if d.LatencyMs > 500 {
		d.LatencyMs = 500
	}
	if d.Output < -1 {
		d.Output = -1
	}
	switch d.Backend {
	case "asio", "wasapi", "waveout", "auto":
	default:
		d.Backend = "auto"
	}
	return d
}

// saveDevices writes the machine settings; a failure is logged, not fatal,
// because the next take can still use the defaults.
func (s *Session) saveDevices() {
	path := s.devPath
	if path == "" {
		path = devicesPath()
	}
	if path == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.Logf("error", "devices: %v", err)
		return
	}
	data, err := json.MarshalIndent(s.dev, "", "  ")
	if err != nil {
		return
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		s.Logf("error", "devices: %v", err)
	}
}

// OutputLatency is the queue the output device still holds. Zero when the
// platform cannot say.
func (s *Session) OutputLatency() time.Duration { return s.engine.OutputLatency() }

// MonitorPeak is the input peak for a meter; zero when not monitoring.
func (s *Session) MonitorPeak() float32 { return s.engine.MonitorLevel() }

// Devices returns a copy of the machine's input settings.
func (s *Session) Devices() DeviceSettings {
	s.recMu.Lock()
	defer s.recMu.Unlock()
	return s.dev
}

// SetDevices applies an input settings patch, persisting it for the next launch.
// The output choice is handed to the audio package here: the backend is opened
// on the next Play, so a change while playing takes effect on the next take
// rather than cutting the current one.
func (s *Session) SetDevices(d DeviceSettings) {
	s.recMu.Lock()
	s.dev = d
	s.recMu.Unlock()
	audio.ConfigureOutput(d.Backend, d.Output)
	s.saveDevices()
}

// SetBackend chooses the output stack ("auto", "asio", "wasapi", "waveout") and
// the WASAPI endpoint (-1 for the console default).
func (s *Session) SetBackend(name string, device int) {
	s.recMu.Lock()
	s.dev.Backend = name
	s.dev.Output = device
	d := s.dev
	s.recMu.Unlock()
	audio.ConfigureOutput(d.Backend, d.Output)
	s.saveDevices()
}

// UseDevice switches the capture and MIDI endpoint by id.
func (s *Session) UseDevice(audioID, midiID int) {
	s.recMu.Lock()
	if audioID >= -1 {
		s.dev.Audio = audioID
	}
	if midiID >= -1 {
		s.dev.MIDI = midiID
	}
	s.recMu.Unlock()
	s.saveDevices()
}

// SetMonitor turns input monitoring on or off.
func (s *Session) SetMonitor(on bool) {
	s.recMu.Lock()
	s.dev.Monitor = on
	s.recMu.Unlock()
	s.engine.Monitor(on)
	s.saveDevices()
}

// SetCountIn sets how many bars of click precede a take.
func (s *Session) SetCountIn(bars int) {
	if bars < 0 {
		bars = 0
	}
	if bars > 4 {
		bars = 4
	}
	s.recMu.Lock()
	s.dev.CountIn = bars
	s.recMu.Unlock()
	s.saveDevices()
}

// SetLatency records the interface's input latency in milliseconds.
func (s *Session) SetLatency(ms int) {
	if ms < 0 {
		ms = 0
	}
	if ms > 500 {
		ms = 500
	}
	s.recMu.Lock()
	s.dev.LatencyMs = ms
	s.recMu.Unlock()
	s.saveDevices()
}

// resolveInputID falls back to the default when the remembered endpoint is
// gone. Hardware changes under a saved setting; a take should not fail for it.
// Ids are not dense (WASAPI occupies 0-999, waveIn 1000+, ASIO 2000), so the
// saved number is matched against the listed ids, not used as an index.
func (s *Session) resolveInputID(id int) int {
	if id < 0 {
		return -1
	}
	for _, d := range audioDevices() {
		if d.ID == id {
			return id
		}
	}
	s.Logf("system", "input device %d is gone; using the default", id)
	return -1
}

func (s *Session) resolveMIDIID(id int) int {
	if id < 0 {
		return -1
	}
	ports := midiPorts()
	if id < len(ports) {
		return id
	}
	s.Logf("system", "MIDI port %d is gone; using the default", id)
	return -1
}
