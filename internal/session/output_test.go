package session

// The output stack is machine data with a document visible through it: the
// choice lives in devices.json, the live backend lives in the engine, and state
// has to report both without lying about either.

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/neko233-com/wisp/internal/audio"
)

func TestBackendChoiceIsRemembered(t *testing.T) {
	s := testSession(t)
	s.SetBackend("wasapi", 1)
	got := s.Devices()
	if got.Backend != "wasapi" || got.Output != 1 {
		t.Fatalf("devices = %+v, want wasapi/1", got)
	}
	if audio.OutputPreference() != "wasapi" || audio.OutputDeviceIndex() != 1 {
		t.Fatalf("the audio package did not receive the choice: %q/%d",
			audio.OutputPreference(), audio.OutputDeviceIndex())
	}
}

func TestBackendChoiceSurvivesAReload(t *testing.T) {
	s := testSession(t)
	s.SetBackend("asio", -1)
	data, err := os.ReadFile(s.devPath)
	if err != nil {
		t.Fatalf("read devices.json: %v", err)
	}
	var d DeviceSettings
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatalf("devices.json is not JSON: %v", err)
	}
	if d.Backend != "asio" || d.Output != -1 {
		t.Fatalf("persisted %+v, want asio/-1", d)
	}
}
func TestUnknownBackendIsRejected(t *testing.T) {
	s := testSession(t)
	s.SetBackend("wasapi", -1)
	if _, err := s.Exec("output.use", map[string]any{"backend": "coreaudio"}); err == nil {
		t.Fatal("an unknown backend must be refused, not silently forwarded")
	}
	if got := s.Devices().Backend; got != "wasapi" {
		t.Fatalf("a refused change altered the setting: %q", got)
	}
}

func TestOutputUseSetsBoth(t *testing.T) {
	s := testSession(t)
	out, err := s.Exec("output.use", map[string]any{"backend": "waveout", "device": 0})
	if err != nil {
		t.Fatalf("output.use: %v", err)
	}
	if out == "" {
		t.Fatal("output.use returned nothing")
	}
	d := s.Devices()
	if d.Backend != "waveout" || d.Output != 0 {
		t.Fatalf("devices = %+v", d)
	}
}

func TestStateReportsTheOutputBlock(t *testing.T) {
	s := testSession(t)
	s.SetBackend("wasapi", 0)
	raw, err := s.Exec("state", nil)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	var doc struct {
		Output struct {
			Backend   string `json:"backend"`
			Device    int    `json:"device"`
			Active    string `json:"active"`
			LatencyMs int    `json:"latencyMs"`
			ASIO      struct {
				Loaded bool `json:"loaded"`
			} `json:"asio"`
		} `json:"output"`
	}
	if err := json.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatalf("state is not JSON: %v", err)
	}
	if doc.Output.Backend != "wasapi" || doc.Output.Device != 0 {
		t.Fatalf("output = %+v", doc.Output)
	}
	if doc.Output.Active == "" {
		t.Fatal("active must name the idle stack, not be empty")
	}
}

func TestDevicesFileKeepsTheBackendFields(t *testing.T) {
	s := testSession(t)
	s.SetBackend("auto", -1)
	data, err := os.ReadFile(s.devPath)
	if err != nil {
		t.Fatalf("read devices.json: %v", err)
	}
	var d DeviceSettings
	if err := json.Unmarshal(data, &d); err != nil {
		t.Fatalf("devices.json is not JSON: %v", err)
	}
	if d.Backend != "auto" || d.Output != -1 {
		t.Fatalf("persisted %+v", d)
	}
}