package audio

import (
	"math"
	"testing"

	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
)

// countNonZero is the cheapest proof that a block carries signal.
func countNonZero(data []float32) int {
	n := 0
	for _, v := range data {
		if v != 0 {
			n++
		}
	}
	return n
}

// TestMonitorRingAddsWhatWasCaptured is the monitoring contract at the ring:
// a pushed block comes out of Pull, summed into the buffer the graph handed it.
func TestMonitorRingAddsWhatWasCaptured(t *testing.T) {
	r := NewMonitorRing(4)
	block := make([]float32, 1024*2)
	for i := range block {
		block[i] = 0.25
	}
	r.Push(block)
	out := make([]float32, 1024*2)
	r.Pull(out, 1024)
	if got := countNonZero(out); got != len(out) {
		t.Fatalf("filled %d of %d samples", got, len(out))
	}
	if math.Abs(float64(out[0])-0.25) > 1e-6 {
		t.Errorf("sample = %.3f, want 0.25", out[0])
	}
	if math.Abs(float64(r.Level())-0.25) > 1e-6 {
		t.Errorf("level = %.3f, want 0.25", r.Level())
	}
}

// TestMonitorRingDropsTheOldest is the anti-latency rule: a producer that
// outruns the graph loses its oldest block, never its newest.
func TestMonitorRingDropsTheOldest(t *testing.T) {
	r := NewMonitorRing(3)
	for i := 1; i <= 5; i++ {
		b := make([]float32, 2)
		b[0], b[1] = float32(i), float32(i)
		r.Push(b)
	}
	out := make([]float32, 6)
	r.Pull(out, 3)
	if out[0] != 3 {
		t.Errorf("first sample %v, want the third push (3)", out[0])
	}
	if out[4] != 5 {
		t.Errorf("last sample %v, want the newest push (5)", out[4])
	}
}

// TestEngineMonitorMixesIntoTheOutput proves the switch reaches the graph: with
// monitoring on, a pushed block is audible; with it off, the same block is not.
func TestEngineMonitorMixesIntoTheOutput(t *testing.T) {
	const sr = 48000
	e := NewEngine(sr, plugins.NewRegistry())
	p := model.NewProject("monitor")
	p.SampleRate = sr
	p.BPM = 120
	e.Sync(p)

	block := make([]float32, 1024*2)
	for i := range block {
		block[i] = 0.4
	}
	frames := 1024

	e.Monitor(true)
	e.PushMonitor(block)
	out := make([]float32, frames*2)
	e.renderBlock(out, frames)
	if countNonZero(out) == 0 {
		t.Fatal("monitoring on but nothing reached the output")
	}

	e.Monitor(false)
	e.PushMonitor(block) // must be ignored while off
	out = make([]float32, frames*2)
	e.renderBlock(out, frames)
	if got := countNonZero(out); got != 0 {
		t.Fatalf("monitoring off but %d samples were mixed", got)
	}
}

// TestLoopWrapResetsTheClickInFlight is the loop bug that was audible: the click
// sounding at the end of the loop carried over the jump.
func TestLoopWrapResetsTheClickInFlight(t *testing.T) {
	const sr = 48000
	e := NewEngine(sr, plugins.NewRegistry())
	p := model.NewProject("loop")
	p.SampleRate = sr
	p.BPM = 120
	p.Loop = model.Loop{Enabled: true, Start: 0, End: 1}
	e.Sync(p)
	g := e.g.Load()
	if g == nil {
		t.Fatal("no graph")
	}
	// Pretend a click is mid-flight, then render across the wrap point.
	g.clickIdx = 500
	out := make([]float32, 8000*2)
	e.renderInto(g, int64(g.spb)-4000, 8000, out)
	if g.clickIdx == 500 {
		t.Fatal("the click in flight survived the loop wrap")
	}
}
