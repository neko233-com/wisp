//go:build windows

package audio

// Picking the output device. Three stacks can carry the mix on Windows, in this
// order of latency and control:
//
//	ASIO    - the interface's own driver, lowest latency, one client (Wisp)
//	WASAPI  - the OS shared engine, ~20 ms, works on every machine
//	waveOut - the 1993 API, ~64 ms, the floor of last resort
//
// "auto" walks that list and keeps the first backend that starts. An explicit
// choice tries only that one and reports why it failed, so a user who picked
// ASIO is told the driver is missing instead of silently hearing WASAPI.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

var (
	outputPref   atomic.Value // string
	outputDevice atomic.Int32 // WASAPI endpoint index, -1 = console default
)

func init() {
	outputPref.Store("auto")
	outputDevice.Store(-1)
}

// ConfigureOutput sets the preferred backend and the WASAPI endpoint. An
// unknown backend name falls back to auto rather than failing: the setting
// comes from a file a user can edit by hand.
func ConfigureOutput(backend string, device int) {
	switch strings.ToLower(strings.TrimSpace(backend)) {
	case "asio", "wasapi", "waveout":
		outputPref.Store(strings.ToLower(strings.TrimSpace(backend)))
	case "auto", "":
		outputPref.Store("auto")
	default:
		outputPref.Store("auto")
	}
	if device < -1 {
		device = -1
	}
	outputDevice.Store(int32(device))
}

// OutputPreference is the configured backend name ("auto" when unset).
func OutputPreference() string {
	v := outputPref.Load()
	if v == nil {
		return "auto"
	}
	return v.(string)
}

// OutputDeviceIndex is the selected WASAPI endpoint.
func OutputDeviceIndex() int { return int(outputDevice.Load()) }

// autoBackend tries the stacks in order and keeps whichever starts.
type autoBackend struct {
	mu     sync.Mutex
	active Backend
	pref   string
}

// NewBackend builds the selector. Start decides which stack actually runs.
func NewBackend() Backend { return &autoBackend{} }

func (b *autoBackend) Name() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.active == nil {
		return OutputPreference() + " · idle"
	}
	return b.active.Name()
}

// Start opens the first backend that accepts the device.
func (b *autoBackend) Start(sr int, render func([]float32, int)) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.active != nil {
		return fmt.Errorf("audio: device already open")
	}
	pref := OutputPreference()
	order := []string{"asio", "wasapi", "waveout"}
	if pref != "auto" {
		order = []string{pref}
	}
	var errs []string
	for _, name := range order {
		var cand Backend
		switch name {
		case "asio":
			cand = newASIOOutput()
		case "wasapi":
			cand = newWASAPIOutput(OutputDeviceIndex())
		case "waveout":
			cand = &winBackend{}
		}
		if cand == nil {
			continue
		}
		if err := cand.Start(sr, render); err != nil {
			errs = append(errs, name+": "+err.Error())
			continue
		}
		b.active = cand
		return nil
	}
	return fmt.Errorf("audio: no output device could start (%s)", strings.Join(errs, "; "))
}

func (b *autoBackend) Stop() {
	b.mu.Lock()
	active := b.active
	b.active = nil
	b.mu.Unlock()
	if active != nil {
		active.Stop()
	}
}

// OutputLatencyFrames forwards to whichever backend is live.
func (b *autoBackend) OutputLatencyFrames() int {
	b.mu.Lock()
	active := b.active
	b.mu.Unlock()
	if active == nil {
		return 0
	}
	if lr, ok := active.(LatencyReporter); ok {
		return lr.OutputLatencyFrames()
	}
	return 0
}

// ActiveBackend names the stack in use, or "" when idle.
func (b *autoBackend) ActiveBackend() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.active == nil {
		return ""
	}
	return b.active.Name()
}

// BackendFromEnv reads WISP_AUDIO and WISP_AUDIO_DEVICE, the two escape hatches
// a user or a test harness has before any settings file exists.
func BackendFromEnv() {
	name := os.Getenv("WISP_AUDIO")
	dev := -1
	if v := os.Getenv("WISP_AUDIO_DEVICE"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			dev = n
		}
	}
	if name != "" || dev != -1 {
		ConfigureOutput(name, dev)
	}
}
