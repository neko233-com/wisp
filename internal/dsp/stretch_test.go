package dsp

import (
	"math"
	"testing"
)

// tone builds an interleaved stereo sine.
func tone(sr int, hz, seconds float64) []float32 {
	n := int(float64(sr) * seconds)
	out := make([]float32, n*2)
	for i := 0; i < n; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*hz*float64(i)/float64(sr)))
		out[i*2], out[i*2+1] = v, v
	}
	return out
}

// energyAt measures one frequency with a Goertzel-style correlation. It is the
// scale-free question a stretcher must answer: which frequency dominates, and
// how long is the buffer.
func energyAt(buf []float32, sr int, hz float64) float64 {
	var re, im float64
	for i := 0; i < len(buf)/2; i++ {
		ph := 2 * math.Pi * hz * float64(i) / float64(sr)
		v := float64(buf[i*2])
		re += v * math.Cos(ph)
		im -= v * math.Sin(ph)
	}
	return re*re + im*im
}

func dominant(buf []float32, sr int, freqs ...float64) float64 {
	best, bestE := freqs[0], -1.0
	for _, f := range freqs {
		if e := energyAt(buf, sr, f); e > bestE {
			best, bestE = f, e
		}
	}
	return best
}

func TestStretchDoublesLengthKeepsPitch(t *testing.T) {
	const sr = 48000
	src := tone(sr, 440, 1)
	out := Stretch(src, 2)
	if len(out) == 0 {
		t.Fatal("stretch returned nothing")
	}
	inFrames, outFrames := len(src)/2, len(out)/2
	if ratio := float64(outFrames) / float64(inFrames); ratio < 1.9 || ratio > 2.1 {
		t.Fatalf("length ratio %.3f, want ~2", ratio)
	}
	if got := dominant(out, sr, 220, 440, 880); got != 440 {
		t.Fatalf("dominant frequency %.0f Hz, want 440", got)
	}
}

func TestStretchHalvesLengthKeepsPitch(t *testing.T) {
	const sr = 48000
	src := tone(sr, 330, 1)
	out := Stretch(src, 0.5)
	inFrames, outFrames := len(src)/2, len(out)/2
	if ratio := float64(outFrames) / float64(inFrames); ratio < 0.4 || ratio > 0.6 {
		t.Fatalf("length ratio %.3f, want ~0.5", ratio)
	}
	if got := dominant(out, sr, 165, 330, 660); got != 330 {
		t.Fatalf("dominant frequency %.0f Hz, want 330", got)
	}
}

func TestPitchShiftOctaveKeepsLength(t *testing.T) {
	const sr = 48000
	src := tone(sr, 440, 1)
	out := PitchShift(src, 12)
	inFrames, outFrames := len(src)/2, len(out)/2
	if ratio := float64(outFrames) / float64(inFrames); ratio < 0.95 || ratio > 1.05 {
		t.Fatalf("length ratio %.3f, want ~1", ratio)
	}
	if got := dominant(out, sr, 440, 880); got != 880 {
		t.Fatalf("dominant frequency %.0f Hz, want 880", got)
	}
}

func TestPitchShiftDownKeepsLength(t *testing.T) {
	const sr = 48000
	src := tone(sr, 440, 1)
	out := PitchShift(src, -12)
	if ratio := float64(len(out)/2) / float64(len(src)/2); ratio < 0.95 || ratio > 1.05 {
		t.Fatalf("length ratio %.3f, want ~1", ratio)
	}
	if got := dominant(out, sr, 220, 440); got != 220 {
		t.Fatalf("dominant frequency %.0f Hz, want 220", got)
	}
}

func TestTransformIdentityIsACopy(t *testing.T) {
	src := tone(48000, 440, 0.1)
	out := Transform(src, 1, 0)
	if len(out) != len(src) {
		t.Fatalf("identity changed length %d → %d", len(src), len(out))
	}
	if &out[0] == &src[0] {
		t.Fatal("identity returned the same buffer; callers mutate clips")
	}
}
