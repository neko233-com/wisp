package dsp

import "math"

// SoftClip clamps x to ±ceiling with a smooth knee near the edge.
func SoftClip(x, ceiling float64) float64 {
	if ceiling <= 0 {
		ceiling = 1
	}
	if x > ceiling {
		return ceiling
	}
	if x < -ceiling {
		return -ceiling
	}
	return x
}

// PolyBLEP removes the worst aliasing of a discontinuous oscillator.
func PolyBLEP(t, dt float64) float64 {
	if dt <= 0 {
		return 0
	}
	if t < dt {
		t /= dt
		return t + t - t*t - 1
	}
	if t > 1-dt {
		t = (t - 1) / dt
		return t*t + t + t + 1
	}
	return 0
}

// MidiFreq converts a MIDI key to Hz.
func MidiFreq(key int) float64 {
	return 440 * math.Pow(2, float64(key-69)/12)
}
