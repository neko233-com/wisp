// Package dsp is Wisp's signal processing kit: filters, envelopes, delays,
// reverb, dynamics. Everything is plain Go float64 and allocation free after
// construction, so it can run on the audio thread.
package dsp

import "math"

// Biquad is a second order IIR section (RBJ cookbook coefficients).
type Biquad struct {
	B0, B1, B2, A1, A2 float64
	Z1, Z2             float64
}

// Reset clears the filter state.
func (f *Biquad) Reset() { f.Z1, f.Z2 = 0, 0 }

// Process filters one sample.
func (f *Biquad) Process(x float64) float64 {
	y := f.B0*x + f.Z1
	f.Z1 = f.B1*x - f.A1*y + f.Z2
	f.Z2 = f.B2*x - f.A2*y
	return y
}

func (f *Biquad) normalize(b0, b1, b2, a0, a1, a2 float64) {
	if a0 == 0 {
		a0 = 1
	}
	f.B0, f.B1, f.B2 = b0/a0, b1/a0, b2/a0
	f.A1, f.A2 = a1/a0, a2/a0
}

// SetLowpass configures a 12 dB/oct lowpass.
func (f *Biquad) SetLowpass(sr, freq, q float64) {
	freq = clamp(freq, 10, sr*0.49)
	w0 := 2 * math.Pi * freq / sr
	alpha := math.Sin(w0) / (2 * q)
	cw := math.Cos(w0)
	f.normalize((1-cw)/2, 1-cw, (1-cw)/2, 1+alpha, -2*cw, 1-alpha)
}

// SetHighpass configures a 12 dB/oct highpass.
func (f *Biquad) SetHighpass(sr, freq, q float64) {
	freq = clamp(freq, 10, sr*0.49)
	w0 := 2 * math.Pi * freq / sr
	alpha := math.Sin(w0) / (2 * q)
	cw := math.Cos(w0)
	f.normalize((1+cw)/2, -(1 + cw), (1+cw)/2, 1+alpha, -2*cw, 1-alpha)
}

// SetPeak configures a peaking EQ band.
func (f *Biquad) SetPeak(sr, freq, q, gainDB float64) {
	freq = clamp(freq, 10, sr*0.49)
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * freq / sr
	alpha := math.Sin(w0) / (2 * q)
	cw := math.Cos(w0)
	f.normalize(1+alpha*a, -2*cw, 1-alpha*a, 1+alpha/a, -2*cw, 1-alpha/a)
}

// SetLowShelf configures a low shelf.
func (f *Biquad) SetLowShelf(sr, freq, gainDB float64) {
	freq = clamp(freq, 10, sr*0.49)
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * freq / sr
	cw, sw := math.Cos(w0), math.Sin(w0)
	alpha := sw / 2 * math.Sqrt2
	ap1, am1 := a+1, a-1
	sq := 2 * math.Sqrt(a) * alpha
	f.normalize(a*(ap1-am1*cw+sq), 2*a*(am1-ap1*cw), a*(ap1-am1*cw-sq),
		ap1+am1*cw+sq, -2*(am1+ap1*cw), ap1+am1*cw-sq)
}

// SetHighShelf configures a high shelf.
func (f *Biquad) SetHighShelf(sr, freq, gainDB float64) {
	freq = clamp(freq, 10, sr*0.49)
	a := math.Pow(10, gainDB/40)
	w0 := 2 * math.Pi * freq / sr
	cw, sw := math.Cos(w0), math.Sin(w0)
	alpha := sw / 2 * math.Sqrt2
	ap1, am1 := a+1, a-1
	sq := 2 * math.Sqrt(a) * alpha
	f.normalize(a*(ap1+am1*cw+sq), -2*a*(am1+ap1*cw), a*(ap1+am1*cw-sq),
		ap1-am1*cw+sq, 2*(am1-ap1*cw), ap1-am1*cw-sq)
}

// SVF is a stable state variable filter giving low, band and high pass at once.
type SVF struct {
	IC1, IC2 float64
}

// Reset clears the filter.
func (f *SVF) Reset() { f.IC1, f.IC2 = 0, 0 }

// Process returns lp, bp, hp for the input.
func (f *SVF) Process(in, cutoff, q, sr float64) (lp, bp, hp float64) {
	if q <= 0.01 {
		q = 0.01
	}
	g := math.Tan(math.Pi * clamp(cutoff, 20, sr*0.45) / sr)
	k := 1 / q
	a1 := 1 / (1 + g*(g+k))
	a2 := g * a1
	a3 := g * a2
	v3 := in - f.IC2
	v1 := a1*f.IC1 + a2*v3
	v2 := f.IC2 + a2*f.IC1 + a3*v3
	f.IC1 = 2*v1 - f.IC1
	f.IC2 = 2*v2 - f.IC2
	return v2, v1, in - k*v1 - v2
}

// ADSR is a linear-attack, exponential-release amplitude envelope in seconds.
type ADSR struct {
	Attack, Decay, Sustain, Release float64
	stage                           int // 0 idle, 1 attack, 2 decay, 3 sustain, 4 release
	value, relStart                 float64
}

// Set updates the envelope times.
func (e *ADSR) Set(a, d, s, r float64) {
	e.Attack, e.Decay, e.Sustain, e.Release = a, d, s, r
}

// NoteOn starts the attack.
func (e *ADSR) NoteOn() { e.stage = 1 }

// NoteOff starts the release, keeping the current level.
func (e *ADSR) NoteOff() {
	if e.stage != 0 && e.stage != 4 {
		e.relStart = e.value
		e.stage = 4
	}
}

// Idle reports whether the envelope has finished.
func (e *ADSR) Idle() bool { return e.stage == 0 }

// Process advances the envelope by one sample.
func (e *ADSR) Process(sr float64) float64 {
	switch e.stage {
	case 1:
		inc := 1 / (math.Max(e.Attack, 0.001) * sr)
		e.value += inc
		if e.value >= 1 {
			e.value = 1
			e.stage = 2
		}
	case 2:
		dec := (1 - e.Sustain) / (math.Max(e.Decay, 0.001) * sr)
		e.value -= dec
		if e.value <= e.Sustain {
			e.value = e.Sustain
			e.stage = 3
		}
	case 3:
		e.value = e.Sustain
	case 4:
		coef := math.Exp(-1 / (math.Max(e.Release, 0.001) * sr))
		e.value *= coef
		if e.value < 1e-4 {
			e.value = 0
			e.stage = 0
		}
	}
	return e.value
}

// XorShift is a tiny deterministic noise source.
type XorShift struct{ S uint64 }

// Next returns a float in [-1, 1).
func (x *XorShift) Next() float64 {
	if x.S == 0 {
		x.S = 0x9e3779b97f4a7c15
	}
	x.S ^= x.S << 13
	x.S ^= x.S >> 7
	x.S ^= x.S << 17
	return float64(int64(x.S)) / float64(1<<63)
}

// DelayLine is a fractional stereo delay.
type DelayLine struct {
	buf  [2][]float64
	pos  int
	size int
}

// NewDelayLine allocates a delay of max seconds at sr.
func NewDelayLine(sr, maxSeconds float64) *DelayLine {
	n := int(sr*maxSeconds) + 4
	return &DelayLine{buf: [2][]float64{make([]float64, n), make([]float64, n)}, size: n}
}

// Reset clears the delay.
func (d *DelayLine) Reset() {
	for i := range d.buf[0] {
		d.buf[0][i], d.buf[1][i] = 0, 0
	}
}

// Write stores one stereo sample.
func (d *DelayLine) Write(l, r float64) {
	d.buf[0][d.pos] = l
	d.buf[1][d.pos] = r
	d.pos = (d.pos + 1) % d.size
}

// Read returns the stereo sample delayed by samples (fractional).
func (d *DelayLine) Read(samples float64) (l, r float64) {
	if samples < 1 {
		samples = 1
	}
	if samples > float64(d.size-2) {
		samples = float64(d.size - 2)
	}
	read := float64(d.pos) - samples
	for read < 0 {
		read += float64(d.size)
	}
	i0 := int(read)
	i1 := (i0 + 1) % d.size
	frac := read - float64(i0)
	for ch := 0; ch < 2; ch++ {
		v := d.buf[ch][i0]*(1-frac) + d.buf[ch][i1]*frac
		if ch == 0 {
			l = v
		} else {
			r = v
		}
	}
	return l, r
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Clamp is the exported version.
func Clamp(v, lo, hi float64) float64 { return clamp(v, lo, hi) }

// DBToGain converts decibels to a linear gain.
func DBToGain(db float64) float64 { return math.Pow(10, db/20) }

// GainToDB converts a linear gain to decibels.
func GainToDB(g float64) float64 {
	if g <= 1e-9 {
		return -120
	}
	return 20 * math.Log10(g)
}

// PanGains returns constant-power left and right gains for pan in [-1, 1].
func PanGains(pan float64) (l, r float64) {
	pan = clamp(pan, -1, 1)
	a := (pan + 1) * math.Pi / 4
	return math.Cos(a), math.Sin(a)
}
