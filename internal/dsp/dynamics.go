package dsp

import (
	"math"
)

// Compressor is a stereo-linked peak compressor with soft knee and makeup gain.
type Compressor struct {
	ThresholdDB float64
	Ratio       float64
	Attack      float64
	Release     float64
	KneeDB      float64
	MakeupDB    float64
	env         float64
	sr          float64
}

// NewCompressor returns a compressor with sensible defaults for sr.
func NewCompressor(sr float64) *Compressor {
	return &Compressor{
		ThresholdDB: -18, Ratio: 3, Attack: 0.01, Release: 0.12,
		KneeDB: 6, MakeupDB: 0, sr: sr,
	}
}

// Reset clears the detector.
func (c *Compressor) Reset() { c.env = 0 }

// Process compresses one stereo sample, returning the gain reduction in dB.
func (c *Compressor) Process(l, r float64) (float64, float64, float64) {
	peak := math.Max(math.Abs(l), math.Abs(r))
	att := math.Exp(-1 / (math.Max(c.Attack, 0.0002) * c.sr))
	rel := math.Exp(-1 / (math.Max(c.Release, 0.005) * c.sr))
	if peak > c.env {
		c.env = att*c.env + (1-att)*peak
	} else {
		c.env = rel*c.env + (1-rel)*peak
	}
	db := GainToDB(c.env)
	over := db - c.ThresholdDB
	var reduce float64
	if over > c.KneeDB/2 {
		reduce = over - over/c.Ratio
	} else if over > -c.KneeDB/2 {
		x := over + c.KneeDB/2
		reduce = (1 - 1/c.Ratio) * x * x / (2 * c.KneeDB)
	}
	g := DBToGain(-reduce + c.MakeupDB)
	return l * g, r * g, reduce
}

// Limiter is a fast brickwall-ish limiter. It looks one sample ahead is not
// needed at 48 kHz for mastering peaks when attack is near zero.
type Limiter struct {
	Ceiling float64 // linear
	gain    float64
	sr      float64
}

// NewLimiter returns a limiter with a -0.3 dB ceiling.
func NewLimiter(sr float64) *Limiter {
	return &Limiter{Ceiling: DBToGain(-0.3), gain: 1, sr: sr}
}

// Process limits one stereo sample.
func (l *Limiter) Process(left, right float64) (float64, float64) {
	peak := math.Max(math.Abs(left), math.Abs(right))
	target := 1.0
	if peak > l.Ceiling {
		target = l.Ceiling / peak
	}
	if target < l.gain {
		l.gain = target
	} else {
		l.gain += (1 - l.gain) * 0.0008
	}
	left *= l.gain
	right *= l.gain
	// Soft clip the last fraction of a dB.
	return SoftClip(left, l.Ceiling), SoftClip(right, l.Ceiling)
}



// Saturation applies a tanh-style drive with input trim and output compensation.
type Saturation struct {
	Drive float64 // 0..1
	Mix   float64
	post  float64
}

// NewSaturation returns a saturation unit.
func NewSaturation() *Saturation { return &Saturation{Drive: 0.35, Mix: 1, post: 1} }

// Process saturates one stereo sample.
func (s *Saturation) Process(l, r float64) (float64, float64) {
	drive := 1 + s.Drive*8
	a := math.Tanh(l * drive)
	b := math.Tanh(r * drive)
	comp := 1 / math.Tanh(drive*0.7)
	outL := a * comp * 0.7
	outR := b * comp * 0.7
	return l*(1-s.Mix) + outL*s.Mix, r*(1-s.Mix) + outR*s.Mix
}

// Chorus is a short modulated stereo delay for width and movement.
type Chorus struct {
	line *DelayLine
	ph   [2]float64
	inc  [2]float64
	depth, mix, rate float64
	sr   float64
	base float64
}

// NewChorus returns a chorus for sr.
func NewChorus(sr float64) *Chorus {
	c := &Chorus{line: NewDelayLine(sr, 0.06), depth: 0.004, mix: 0.25, rate: 0.6, sr: sr, base: 0.012}
	c.inc[0] = c.rate / sr
	c.inc[1] = c.rate * 1.31 / sr
	c.ph[1] = 0.25
	return c
}

// Set enables tuning at runtime.
func (c *Chorus) Set(rate, depth, mix float64) {
	c.rate = clamp(rate, 0.05, 5)
	c.depth = clamp(depth, 0, 0.01)
	c.mix = clamp(mix, 0, 1)
	c.inc[0] = c.rate / c.sr
	c.inc[1] = c.rate * 1.31 / c.sr
}

// Process applies chorus.
func (c *Chorus) Process(l, r float64) (float64, float64) {
	var wl, wr float64
	for ch := 0; ch < 2; ch++ {
		mod := math.Sin(c.ph[ch]*2*math.Pi) * c.depth * c.sr
		in := l
		if ch == 1 {
			in = r
		}
		c.line.Write(in, in)
		dl, dr := c.line.Read(c.base*c.sr + mod)
		if ch == 0 {
			wl = dl
		} else {
			wr = dr
		}
		c.ph[ch] += c.inc[ch]
		if c.ph[ch] >= 1 {
			c.ph[ch]--
		}
	}
	return l*(1-c.mix) + wl*c.mix, r*(1-c.mix) + wr*c.mix
}
