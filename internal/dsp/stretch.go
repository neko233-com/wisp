// Package dsp holds the signal math the engine composes: pan law, envelopes,
// dynamics, reverb, and the offline time/pitch transforms. Nothing here touches
// a device or a project.
package dsp

import "math"

// stretchFrame is the grain length. 2048 at 48 kHz is 43 ms: long enough to
// hold a low note, short enough that a transient does not smear across a bar.
const stretchFrame = 2048

// Stretch changes a stereo buffer's duration by ratio (2 means twice as long)
// while keeping its pitch. It is overlap-add with a phase search: every grain is
// read from the source at the position the ratio asks for, then nudged inside a
// small window to line its waveform up with the grain before it. Pitch survives
// because grains are copied, never resampled; only their spacing changes.
//
// It is an offline transform. The engine calls it once per (path, stretch,
// pitch) and caches the result, so the audio callback never runs it.
func Stretch(src []float32, ratio float64) []float32 {
	if len(src) < 8 {
		return append([]float32(nil), src...)
	}
	if ratio <= 0 {
		return nil
	}
	if math.Abs(ratio-1) < 1e-6 {
		return append([]float32(nil), src...)
	}
	inFrames := len(src) / 2
	want := int(math.Round(float64(inFrames) * ratio))
	if want < 1 {
		return nil
	}
	// A very short source gets a smaller grain so there is still overlap.
	frame := stretchFrame
	for frame > 128 && frame >= inFrames/2 {
		frame /= 2
	}
	hopOut := frame / 4
	tol := hopOut / 4
	if tol < 1 {
		tol = 1
	}
	corrLen := frame - hopOut
	if corrLen > 1024 {
		corrLen = 1024
	}
	win := hann(frame)
	total := want + frame
	out := make([]float32, total*2)
	wsum := make([]float32, total)

	prevIn := -1
	written := 0
	// One output sample advances the source by 1/ratio: that is the whole trick.
	for o := 0; o < want; o += hopOut {
		target := int(math.Round(float64(o) / ratio))
		best := target
		if prevIn >= 0 && target+tol+corrLen <= inFrames {
			best = alignGrain(src, inFrames, target, tol, prevIn+hopOut, corrLen)
		}
		if best >= inFrames {
			break
		}
		for i := 0; i < frame; i++ {
			s := best + i
			if s >= inFrames {
				break
			}
			of := o + i
			if of >= total {
				break
			}
			w := win[i]
			out[of*2] += src[s*2] * w
			out[of*2+1] += src[s*2+1] * w
			wsum[of] += w
		}
		if of := o + frame; of > written {
			written = of
		}
		prevIn = best
		if best+frame >= inFrames {
			break
		}
	}
	if written > want {
		written = want
	}
	if written <= 0 {
		return nil
	}
	for i := 0; i < written; i++ {
		w := wsum[i]
		if w < 1e-3 {
			out[i*2], out[i*2+1] = 0, 0
			continue
		}
		out[i*2] /= w
		out[i*2+1] /= w
	}
	return out[:written*2]
}

// alignGrain returns the source offset within ±tol of target whose waveform best
// matches the reference grain already committed. The bound is what keeps the
// stretcher from collapsing into "copy at the same speed": a fully matched
// neighbour sits at prevIn+hopOut, which tol is always small enough to exclude.
func alignGrain(src []float32, inFrames, target, tol, refStart, length int) int {
	if length < 32 {
		length = 32
	}
	from := target - tol
	if from < 0 {
		from = 0
	}
	to := target + tol
	best, bestScore := target, math.Inf(-1)
	for c := from; c <= to && c+length <= inFrames; c++ {
		var dot, ea, eb float64
		for i := 0; i < length; i += 4 {
			a := float64(src[(c+i)*2])
			b := float64(src[(refStart+i)*2])
			dot += a * b
			ea += a * a
			eb += b * b
		}
		if ea < 1e-12 || eb < 1e-12 {
			continue
		}
		score := dot / math.Sqrt(ea*eb)
		if score > bestScore {
			bestScore, best = score, c
		}
	}
	return best
}

// Resample changes the playback rate by factor: 2 halves the frames and doubles
// the frequency. It is linear interpolation, which is all an offline pitch move
// needs before the stretcher puts the length back.
func Resample(src []float32, factor float64) []float32 {
	if len(src) < 4 || factor <= 0 {
		return append([]float32(nil), src...)
	}
	if math.Abs(factor-1) < 1e-9 {
		return append([]float32(nil), src...)
	}
	inFrames := len(src) / 2
	outFrames := int(math.Round(float64(inFrames) / factor))
	if outFrames < 1 {
		outFrames = 1
	}
	out := make([]float32, outFrames*2)
	for i := 0; i < outFrames; i++ {
		pos := float64(i) * factor
		i0 := int(pos)
		if i0 >= inFrames {
			i0 = inFrames - 1
		}
		i1 := i0 + 1
		if i1 >= inFrames {
			i1 = inFrames - 1
		}
		frac := float32(pos - float64(i0))
		out[i*2] = src[i0*2] + (src[i1*2]-src[i0*2])*frac
		out[i*2+1] = src[i0*2+1] + (src[i1*2+1]-src[i0*2+1])*frac
	}
	return out
}

// PitchShift moves a buffer by semitones and keeps its length: resample to get
// the frequency, stretch to put the duration back.
func PitchShift(src []float32, semitones float64) []float32 {
	if math.Abs(semitones) < 1e-6 || len(src) < 8 {
		return append([]float32(nil), src...)
	}
	k := math.Pow(2, semitones/12)
	return Stretch(Resample(src, k), k)
}

// Transform applies both clip moves in one pass. Identity values are skipped so a
// plain clip never pays for the stretcher.
func Transform(src []float32, stretch, semitones float64) []float32 {
	if stretch <= 0 {
		stretch = 1
	}
	out := append([]float32(nil), src...)
	if math.Abs(stretch-1) > 1e-6 {
		out = Stretch(out, stretch)
	}
	if math.Abs(semitones) > 1e-6 {
		out = PitchShift(out, semitones)
	}
	return out
}

func hann(n int) []float32 {
	w := make([]float32, n)
	for i := 0; i < n; i++ {
		w[i] = float32(0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n)))
	}
	return w
}
