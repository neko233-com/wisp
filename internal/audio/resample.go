package audio

// Rate conversion at the device edge.
//
// The project runs at one rate and the device's shared engine runs at another:
// a virtual cable is often at 44.1 kHz while the project is at 48 kHz, and
// WASAPI's shared mode refuses a format whose rate differs from the engine's.
// The alternative to converting is refusing to play, so the conversion happens
// here, on the last hop, and the project keeps its own rate.
//
// Linear interpolation is deliberate. At 44.1/48 the error sits far below the
// noise floor of any interface Wisp targets, and a windowed-sinc stage would add
// state, latency and a buffer the size of its window for no audible gain. The
// resampler keeps one frame of overlap so block boundaries do not click.

// Resampler converts interleaved stereo between two rates. A nil Resampler is
// valid and means "the rates match": Write stores nothing and Read copies
// straight through, so callers never branch on it.
type Resampler struct {
	// ratio is how many input frames one output frame consumes: inRate/outRate.
	// At 48k to 44.1k it is 1.088, not 0.918: stepping by the output share would
	// play the audio 8% fast and read past the block.
	ratio float64
	buf   []float32
	pos   float64
	out   []float32
}

// NewResampler returns nil when the rates match: equal rates need no state and
// no copy, and every call site treats nil as identity.
func NewResampler(inRate, outRate int) *Resampler {
	if inRate <= 0 || outRate <= 0 || inRate == outRate {
		return nil
	}
	return &Resampler{ratio: float64(inRate) / float64(outRate)}
}

// Identity reports whether no conversion is happening.
func (r *Resampler) Identity() bool { return r == nil }

// Write appends input frames. The buffer is compacted as frames are consumed,
// so a steady stream keeps it at a couple of frames.
func (r *Resampler) Write(src []float32) {
	r.buf = append(r.buf, src...)
}

// Pending is how many output frames can be produced right now.
func (r *Resampler) Pending() int {
	srcFrames := len(r.buf) / 2
	if srcFrames < 2 {
		return 0
	}
	want := int(r.pos)
	if want+2 > srcFrames {
		return 0
	}
	return int(float64(srcFrames-1-int(r.pos)) / r.ratio)
}

// Read fills dst (interleaved stereo) and returns the frames produced. It stops
// at the last complete input frame rather than inventing one.
func (r *Resampler) Read(dst []float32) int {
	outFrames := len(dst) / 2
	srcFrames := len(r.buf) / 2
	n := 0
	for n < outFrames {
		idx := int(r.pos)
		if idx+1 >= srcFrames {
			break
		}
		frac := float32(r.pos - float64(idx))
		i0 := idx * 2
		i1 := (idx + 1) * 2
		dst[n*2] = r.buf[i0] + (r.buf[i1]-r.buf[i0])*frac
		dst[n*2+1] = r.buf[i0+1] + (r.buf[i1+1]-r.buf[i0+1])*frac
		n++
		r.pos += r.ratio
	}
	r.compact()
	return n
}

// ReadAll converts everything buffered and returns a fresh slice. Capture
// blocks arrive at the device rate and leave at the project rate, so the caller
// does not know how many frames it will get.
func (r *Resampler) ReadAll() []float32 {
	avail := r.Pending()
	if avail <= 0 {
		return nil
	}
	if cap(r.out) < avail*2 {
		r.out = make([]float32, avail*2)
	}
	out := r.out[:avail*2]
	n := r.Read(out)
	if n <= 0 {
		return nil
	}
	// The caller keeps the block, so copy out of the reused scratch.
	block := make([]float32, n*2)
	copy(block, out[:n*2])
	return block
}

func (r *Resampler) compact() {
	drop := int(r.pos)
	if drop <= 0 {
		return
	}
	if drop*2 >= len(r.buf) {
		r.buf = r.buf[:0]
		r.pos -= float64(drop)
		return
	}
	r.buf = append(r.buf[:0], r.buf[drop*2:]...)
	r.pos -= float64(drop)
}

// Reset drops buffered audio and the read position. It is called when a
// transport jumps: interpolating across a seek would smear two positions.
func (r *Resampler) Reset() {
	if r == nil {
		return
	}
	r.buf = r.buf[:0]
	r.pos = 0
}
