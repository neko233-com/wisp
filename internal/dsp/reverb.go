package dsp

// Reverb is a Freeverb-style stereo reverb: eight damped comb filters and four
// allpass filters per channel, plus a short pre-delay.
type Reverb struct {
	combs    [2][8]comb
	allpass  [2][4]allpass
	pre      *DelayLine
	preSamps float64
	damp     float64
	mix      float64
}

type comb struct {
	buf []float64
	pos int
	fb  float64
}

func (c *comb) process(x, damp float64) float64 {
	out := c.buf[c.pos]
	c.fb = out*(1-damp) + c.fb*damp
	c.buf[c.pos] = x + c.fb*0.84
	c.pos = (c.pos + 1) % len(c.buf)
	return out
}

type allpass struct {
	buf []float64
	pos int
}

func (a *allpass) process(x float64) float64 {
	bufout := a.buf[a.pos]
	a.buf[a.pos] = x + bufout*0.5
	a.pos = (a.pos + 1) % len(a.buf)
	return bufout - x
}

// NewReverb builds a reverb for sample rate sr.
func NewReverb(sr float64) *Reverb {
	spread := int(sr / 44100 * 23)
	combTuning := []int{1116, 1188, 1277, 1356, 1422, 1491, 1557, 1617}
	apTuning := []int{556, 441, 341, 225}
	r := &Reverb{pre: NewDelayLine(sr, 0.25), damp: 0.3, mix: 1}
	for ch := 0; ch < 2; ch++ {
		for i, t := range combTuning {
			n := int(float64(t)*sr/44100) + 1
			if ch == 1 {
				n += spread
			}
			r.combs[ch][i] = comb{buf: make([]float64, n)}
		}
		for i, t := range apTuning {
			n := int(float64(t)*sr/44100) + 1
			if ch == 1 {
				n += spread
			}
			r.allpass[ch][i] = allpass{buf: make([]float64, n)}
		}
	}
	return r
}

// SetDamp sets high frequency damping (0..1).
func (r *Reverb) SetDamp(d float64) { r.damp = clamp(d, 0, 0.95) }

// SetMix sets the wet amount (0..1).
func (r *Reverb) SetMix(m float64) { r.mix = clamp(m, 0, 1) }

// SetPreDelay sets the pre-delay in seconds.
func (r *Reverb) SetPreDelay(sec, sr float64) { r.preSamps = clamp(sec, 0, 0.2) * sr }

// Process mixes the reverb into l, r.
func (r *Reverb) Process(l, r2 float64) (float64, float64) {
	r.pre.Write(l, r2)
	inL, inR := l, r2
	if r.preSamps > 0.5 {
		inL, inR = r.pre.Read(r.preSamps)
	}
	in := (inL + inR) * 0.5
	var wet [2]float64
	for ch := 0; ch < 2; ch++ {
		x := in + inR*0.12*float64(1-ch*2)
		var acc float64
		for i := range r.combs[ch] {
			acc += r.combs[ch][i].process(x, r.damp)
		}
		for i := range r.allpass[ch] {
			acc = r.allpass[ch][i].process(acc)
		}
		wet[ch] = acc * 0.25
	}
	return l*(1-r.mix) + wet[0]*r.mix, r2*(1-r.mix) + wet[1]*r.mix
}

// Reset clears all reverb state.
func (r *Reverb) Reset() {
	for ch := 0; ch < 2; ch++ {
		for i := range r.combs[ch] {
			clear(r.combs[ch][i].buf)
			r.combs[ch][i].fb = 0
			r.combs[ch][i].pos = 0
		}
		for i := range r.allpass[ch] {
			clear(r.allpass[ch][i].buf)
			r.allpass[ch][i].pos = 0
		}
	}
	r.pre.Reset()
}
