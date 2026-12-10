package audio

import "math"

// The metronome is a monitoring click. It is generated once per graph as two
// short decaying sines (accent and plain) and mixed after the master fader, so
// turning the master down does not silence the count and a render never carries
// it.

// clickSample builds one click: a decaying sine burst with a fast attack. The
// decay is exponential over 35 ms, which is short enough to stay out of the way
// of the next beat at 300 BPM.
func clickSample(sr, hz int, amp float64) []float32 {
	if sr <= 0 {
		return nil
	}
	n := sr * 35 / 1000
	if n < 64 {
		n = 64
	}
	out := make([]float32, n*2)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(sr)
		env := math.Exp(-t / 0.010)
		// A 1 ms cosine fade-in kills the click at sample zero.
		atk := 1.0
		if i < sr/1000 {
			atk = 0.5 - 0.5*math.Cos(math.Pi*float64(i)/float64(sr/1000))
		}
		v := float32(amp * env * atk * math.Sin(2*math.Pi*float64(hz)*t))
		out[i*2], out[i*2+1] = v, v
	}
	return out
}

// renderClicks mixes the beat grid into a finished block. start is the block's
// absolute frame, so the grid is the project's, not the block's: a click lands
// on the same beat whether playback started there or ran into it.
func (g *graph) renderClicks(start int64, frames int, out []float32) {
	if g.clickIdx >= 0 {
		g.mixClick(out, 0, frames)
	}
	if frames <= 0 || g.spb <= 0 {
		return
	}
	base := float64(start) / g.spb
	next := math.Ceil(base - 1e-9)
	for {
		frame := int64(math.Round(next * g.spb))
		off := int(frame - start)
		if off >= frames {
			break
		}
		if off >= 0 {
			g.clickIdx = 0
			g.clickIsHi = int(math.Round(next))%g.metroNum == 0
			g.mixClick(out, off, frames)
		}
		next++
	}
}

// mixClick adds the active click from sample offset off onward.
func (g *graph) mixClick(out []float32, off, frames int) {
	if g.clickIdx < 0 {
		return
	}
	buf := g.clickLo
	if g.clickIsHi {
		buf = g.clickHi
	}
	if len(buf) == 0 {
		g.clickIdx = -1
		return
	}
	level := float32(g.metroLevel.Get())
	for i := off; i < frames; i++ {
		if g.clickIdx >= len(buf)/2 {
			g.clickIdx = -1
			return
		}
		v := buf[g.clickIdx*2] * level
		out[i*2] += v
		out[i*2+1] += v
		g.clickIdx++
	}
}
