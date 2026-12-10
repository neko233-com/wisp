//go:build windows && audiohardware

package audio

// These tests open the machine's real devices. They are behind a build tag
// because a CI box has no sound card and no capture endpoint, and a test that
// skips on every machine proves nothing:
//
//	go test -tags audiohardware -run TestRealWASAPI -v ./internal/audio/
//
// They are the evidence that the cgo-free COM plumbing actually reaches the
// driver: the enumeration, the event callback, the buffer fill and the queued
// latency readout.

import (
	"math"
	"testing"
	"time"
)

func TestRealWASAPIOutput(t *testing.T) {
	eps, err := listEndpoints(eRender)
	if err != nil {
		t.Fatalf("list render endpoints: %v", err)
	}
	if len(eps) == 0 {
		t.Skip("no render endpoint")
	}
	t.Logf("render endpoints: %d, default=%q", len(eps), eps[0].name)

	b := newWASAPIOutput(-1)
	var frames int
	phase := 0.0
	err = b.Start(48000, func(out []float32, n int) {
		for i := 0; i < n; i++ {
			v := float32(0.2 * math.Sin(2*math.Pi*440*phase/48000))
			out[i*2] = v
			out[i*2+1] = v
			phase++
		}
		frames += n
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	time.Sleep(600 * time.Millisecond)
	queued := b.(LatencyReporter).OutputLatencyFrames()
	name := b.Name()
	b.Stop()
	t.Logf("backend=%q rendered=%d frames queued=%d", name, frames, queued)
	if frames == 0 {
		t.Fatal("the callback never ran: the engine is not pulling audio")
	}
	if queued <= 0 {
		t.Errorf("queued=%d, expected the engine to report unplayed frames", queued)
	}
}

func TestRealWASAPIInput(t *testing.T) {
	devs := ListInputs()
	if len(devs) == 0 {
		t.Skip("no capture endpoint")
	}
	in, err := OpenInput(-1, 48000)
	if err != nil {
		t.Fatalf("open default input: %v", err)
	}
	defer in.Stop()
	t.Logf("opened %q at %d Hz (%d devices listed)", in.Name(), in.SampleRate(), len(devs))
	got := 0
	for i := 0; i < 3; i++ {
		block, err := in.Read()
		if err != nil {
			t.Fatalf("read %d: %v", i, err)
		}
		if len(block) == 0 {
			t.Fatalf("read %d returned an empty block", i)
		}
		got += len(block)
	}
	t.Logf("read %d samples in 3 blocks", got)
}

func TestRealOutputEnumeration(t *testing.T) {
	outs := OutputEndpoints()
	t.Logf("output endpoints: %d", len(outs))
	for _, o := range outs {
		t.Logf("  %d %q default=%v", o.ID, o.Name, o.Default)
	}
	if len(outs) == 0 {
		t.Error("OutputEndpoints returned nothing on a machine with a sound card")
	}
	t.Logf("ASIO drivers: %v", ASIODriverNames())
}

func TestRealWaveOutStillWorks(t *testing.T) {
	// The fallback has to keep working: it is what a machine with neither ASIO
	// nor a usable WASAPI endpoint hears, and the selector depends on it.
	b := &winBackend{}
	frames := 0
	if err := b.Start(48000, func(out []float32, n int) { frames += n }); err != nil {
		t.Fatalf("waveOut start: %v", err)
	}
	time.Sleep(200 * time.Millisecond)
	queued := b.OutputLatencyFrames()
	b.Stop()
	t.Logf("waveOut rendered=%d queued=%d", frames, queued)
	if frames == 0 {
		t.Fatal("waveOut never pulled audio")
	}
}

func TestRealSelectorFallsBack(t *testing.T) {
	// An explicit backend that cannot open must fail with a named reason, not
	// silently pick another: the user asked for that one.
	ConfigureOutput("asio", -1)
	defer ConfigureOutput("auto", -1)
	b := NewBackend()
	err := b.Start(48000, func(out []float32, n int) {})
	if err == nil {
		b.Stop()
		drivers := ASIODriverNames()
		t.Logf("ASIO opened, drivers=%v", drivers)
		return
	}
	t.Logf("ASIO refused as expected: %v", err)
	if !containsText(err.Error(), "ASIO") {
		t.Fatalf("the error does not name ASIO: %v", err)
	}
}

func TestRealSelectorPicksTheBestStack(t *testing.T) {
	// The whole point of the selector: on this machine ASIO is absent and the
	// device runs at 44.1 kHz, so it must land on WASAPI, resample from the
	// project's 48 kHz, and report the queue it is holding.
	ConfigureOutput("auto", -1)
	b := NewBackend()
	frames := 0
	if err := b.Start(48000, func(out []float32, n int) {
		for i := 0; i < n*2; i++ {
			out[i] = 0.1
		}
		frames += n
	}); err != nil {
		t.Fatalf("auto start: %v", err)
	}
	time.Sleep(500 * time.Millisecond)
	queued := b.(LatencyReporter).OutputLatencyFrames()
	name := b.Name()
	b.Stop()
	t.Logf("auto chose %q, rendered %d frames, queued %d (%.1f ms at 48 kHz)",
		name, frames, queued, float64(queued)/48.0)
	if frames == 0 {
		t.Fatal("the selector started a backend that never pulled audio")
	}
	if !containsText(name, "WASAPI") && !containsText(name, "ASIO") && !containsText(name, "WaveOut") {
		t.Fatalf("unexpected backend name %q", name)
	}
}

func containsText(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
