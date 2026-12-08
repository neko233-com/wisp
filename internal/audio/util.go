package audio

import (
	"encoding/binary"
	"math"
)

// resampleTo converts a source to sr using linear interpolation. Wisp keeps
// audio in memory at the project rate so the render loop never resamples.
func resampleTo(src *Source, sr int) *Source {
	if src.SampleRate == sr || src.SampleRate <= 0 {
		return src
	}
	ratio := float64(src.SampleRate) / float64(sr)
	frames := int64(float64(src.Frames) / ratio)
	if frames < 1 {
		frames = 1
	}
	out := make([]float32, frames*2)
	for i := int64(0); i < frames; i++ {
		pos := float64(i) * ratio
		i0 := int(pos)
		i1 := i0 + 1
		if i1 >= int(src.Frames) {
			i1 = int(src.Frames) - 1
		}
		frac := float32(pos - float64(i0))
		for ch := 0; ch < 2; ch++ {
			a := src.Data[i0*2+ch]
			b := src.Data[i1*2+ch]
			out[int(i)*2+ch] = a + (b-a)*frac
		}
	}
	return &Source{
		Path: src.Path, SampleRate: sr, Channels: 2, Frames: frames, Data: out,
	}
}

// EncodePCM16 converts stereo float32 to little endian 16 bit PCM bytes.
func EncodePCM16(dst []byte, samples []float32) {
	n := len(samples)
	if len(dst) < n*2 {
		return
	}
	for i := 0; i < n; i++ {
		v := samples[i]
		if v > 1 {
			v = 1
		}
		if v < -1 {
			v = -1
		}
		binary.LittleEndian.PutUint16(dst[i*2:], uint16(int16(v*32767)))
	}
}

// meter returns the peak of a buffer, for level meters.
func meter(buf []float32) float32 {
	var peak float32
	for _, v := range buf {
		a := float32(math.Abs(float64(v)))
		if a > peak {
			peak = a
		}
	}
	return peak
}
