package audio

import (
	"math"
	"testing"
)

func TestResamplerIdentityWhenRatesMatch(t *testing.T) {
	if r := NewResampler(48000, 48000); r != nil {
		t.Fatal("equal rates must produce a nil resampler so callers can skip the stage")
	}
}

func TestResamplerKeepsTheFrameRatio(t *testing.T) {
	// 48 kHz in, 44.1 kHz out: a second of input must produce 44100 frames.
	r := NewResampler(48000, 44100)
	const frames = 48000
	src := make([]float32, frames*2)
	for i := 0; i < frames; i++ {
		src[i*2] = float32(math.Sin(2 * math.Pi * 440 * float64(i) / 48000))
		src[i*2+1] = src[i*2]
	}
	r.Write(src)
	out := make([]float32, 44100*2)
	n := r.Read(out)
	if n < 44000 || n > 44100 {
		t.Fatalf("produced %d frames from %d, expected ~44100", n, frames)
	}
}

func TestResamplerKeepsTheFrequency(t *testing.T) {
	// A 440 Hz sine at 48 kHz must still zero-cross 880 times a second after
	// conversion; anything else means the ratio ran backwards.
	r := NewResampler(48000, 44100)
	const frames = 48000
	src := make([]float32, frames*2)
	for i := 0; i < frames; i++ {
		v := float32(math.Sin(2 * math.Pi * 440 * float64(i) / 48000))
		src[i*2], src[i*2+1] = v, v
	}
	r.Write(src)
	out := make([]float32, 44100*2)
	n := r.Read(out)
	crossings := 0
	prev := out[0]
	for i := 1; i < n; i++ {
		v := out[i*2]
		if (prev < 0 && v >= 0) || (prev > 0 && v <= 0) {
			crossings++
		}
		prev = v
	}
	t.Logf("n=%d crossings=%d", n, crossings)
	if crossings < 860 || crossings > 900 {
		t.Fatalf("%d zero crossings in a second of 440 Hz, expected ~880", crossings)
	}
}

func TestResamplerIsChunkIndependent(t *testing.T) {
	// The same signal fed in one block and in twenty must land on the same
	// samples: the interpolation state has to survive a block boundary, or a
	// steady tone would wobble once per buffer.
	makeSrc := func(n int) []float32 {
		s := make([]float32, n*2)
		for i := 0; i < n; i++ {
			v := float32(math.Sin(2 * math.Pi * 300 * float64(i) / 44100))
			s[i*2], s[i*2+1] = v, v
		}
		return s
	}
	whole := NewResampler(44100, 48000)
	src := makeSrc(4410)
	whole.Write(src)
	a := whole.ReadAll()

	chunked := NewResampler(44100, 48000)
	var b []float32
	for i := 0; i < 4410; i += 441 {
		chunked.Write(makeSrc(4410)[i*2 : (i+441)*2])
		b = append(b, chunked.ReadAll()...)
	}
	if len(a) < len(b)-4 || len(a) > len(b)+4 {
		t.Fatalf("whole=%d samples, chunked=%d", len(a), len(b))
	}
	// One frame is lost at each block edge because the interpolator needs its
	// right neighbour; the samples that both produce must be identical.
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if math.Abs(float64(a[i]-b[i])) > 1e-6 {
			t.Fatalf("sample %d differs: %f vs %f", i, a[i], b[i])
		}
	}
}

func TestResamplerResetDropsState(t *testing.T) {
	r := NewResampler(48000, 44100)
	r.Write([]float32{0.5, 0.5, 0.5, 0.5})
	r.Reset()
	if got := r.Pending(); got != 0 {
		t.Fatalf("Pending after Reset = %d, want 0", got)
	}
}
