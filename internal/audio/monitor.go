package audio

import (
	"math"
	"sync"
	"sync/atomic"
)

// MonitorRing carries captured blocks from the input reader to the audio
// thread. Push copies, Pull drains; when the producer outruns the graph the
// oldest block is dropped so monitoring latency never grows without bound.
//
// It is deliberately small and block-granular: a player wants to hear
// themselves now, not sample-accurately, and 8 blocks is ~170 ms at 48 kHz.
type MonitorRing struct {
	mu     sync.Mutex
	blocks [][]float32
	head   int
	tail   int
	n      int
	level  atomic.Uint32
}

// NewMonitorRing builds a ring with slots blocks of headroom.
func NewMonitorRing(slots int) *MonitorRing {
	if slots < 2 {
		slots = 2
	}
	return &MonitorRing{blocks: make([][]float32, slots)}
}

// Push copies a captured block into the ring and records its peak.
func (r *MonitorRing) Push(b []float32) {
	if r == nil || len(b) == 0 {
		return
	}
	var peak float32
	for _, v := range b {
		if a := float32(math.Abs(float64(v))); a > peak {
			peak = a
		}
	}
	r.level.Store(math.Float32bits(peak))
	cp := make([]float32, len(b))
	copy(cp, b)
	r.mu.Lock()
	r.blocks[r.tail] = cp
	r.tail = (r.tail + 1) % len(r.blocks)
	if r.n == len(r.blocks) {
		r.head = (r.head + 1) % len(r.blocks)
	} else {
		r.n++
	}
	r.mu.Unlock()
}

// Pull adds whatever is queued to out, up to frames stereo frames. A partial
// block is cut, not queued for later: monitoring must not drift behind the ear.
func (r *MonitorRing) Pull(out []float32, frames int) {
	if r == nil || frames <= 0 {
		return
	}
	need := frames * 2
	if need > len(out) {
		need = len(out)
	}
	written := 0
	for written < need {
		r.mu.Lock()
		if r.n == 0 {
			r.mu.Unlock()
			return
		}
		b := r.blocks[r.head]
		r.blocks[r.head] = nil
		r.head = (r.head + 1) % len(r.blocks)
		r.n--
		r.mu.Unlock()
		for i := 0; i < len(b) && written < need; i++ {
			out[written] += b[i]
			written++
		}
	}
}

// Level is the peak of the last pushed block, for the input meter.
func (r *MonitorRing) Level() float32 {
	if r == nil {
		return 0
	}
	return math.Float32frombits(r.level.Load())
}

// Clear drops queued blocks, for when monitoring or the take stops.
func (r *MonitorRing) Clear() {
	if r == nil {
		return
	}
	r.mu.Lock()
	for i := range r.blocks {
		r.blocks[i] = nil
	}
	r.head, r.tail, r.n = 0, 0, 0
	r.mu.Unlock()
	r.level.Store(0)
}

// Monitor turns input monitoring on or off. The live graph is patched in place:
// toggling the monitor never rebuilds the render graph mid-note.
func (e *Engine) Monitor(on bool) {
	e.monOn.Store(on)
	if g := e.g.Load(); g != nil {
		g.monOn.Store(on)
	}
	if !on {
		e.mon.Clear()
	}
}

// Monitoring reports whether input is being monitored.
func (e *Engine) Monitoring() bool { return e.monOn.Load() }

// PushMonitor hands a captured block to the audio thread when monitoring is on.
func (e *Engine) PushMonitor(block []float32) {
	if e.monOn.Load() {
		e.mon.Push(block)
	}
}

// MonitorLevel is the input peak for a meter; zero when not monitoring.
func (e *Engine) MonitorLevel() float32 { return e.mon.Level() }
