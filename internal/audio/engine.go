package audio

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/neko233-com/wisp/internal/dsp"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/sound"
)

// Backend is an audio output device that pulls interleaved stereo blocks.
type Backend interface {
	Start(sr int, render func(out []float32, frames int)) error
	Stop()
	Name() string
}

// Engine owns the render graph, the transport clock and the output device.
// The UI mutates a Project and calls Sync; the audio thread only ever reads the
// immutable graph published by Sync.
type Engine struct {
	mu      sync.Mutex
	reg     *plugins.Registry
	sr      int
	g       atomic.Pointer[graph]
	states  map[string]*trackState
	srcMu   sync.Mutex
	sources map[string]*Source
	proj    *model.Project

	playing  atomic.Bool
	pos      atomic.Int64
	finished atomic.Bool
	levels   [2]atomic.Uint32
	backend  Backend
	loadErrs atomic.Value // []string
	// live holds notes played from an input device or the agent bridge that are
	// not yet in any clip. The audio thread swaps the list out once per block, so
	// a key press is heard within one buffer and is never played twice.
	live atomic.Pointer[[]liveEvent]
	// mon carries captured blocks to the graph while monitoring is on.
	mon   *MonitorRing
	monOn atomic.Bool
}

// liveEvent is a note from the outside world: monitoring, or an overdub being
// recorded. It is not document data, so it never touches the project.
type liveEvent struct {
	track string
	key   int
	vel   float64
	off   bool
}

// LiveNote sends a note to a track's instrument without writing it to a clip.
// The session uses it for MIDI monitoring; recording keeps its own copy.
func (e *Engine) LiveNote(trackID string, key int, vel float64, off bool) {
	ev := liveEvent{track: trackID, key: key, vel: vel, off: off}
	for {
		old := e.live.Load()
		var next []liveEvent
		if old != nil {
			next = make([]liveEvent, len(*old), len(*old)+1)
			copy(next, *old)
		}
		next = append(next, ev)
		if e.live.CompareAndSwap(old, &next) {
			return
		}
	}
}

// ClearLive drops pending live notes, for a track or for everything.
func (e *Engine) ClearLive(trackID string) {
	if trackID == "" {
		e.live.Store(&[]liveEvent{})
		return
	}
	old := e.live.Load()
	if old == nil {
		return
	}
	next := make([]liveEvent, 0, len(*old))
	for _, ev := range *old {
		if ev.track != trackID {
			next = append(next, ev)
		}
	}
	e.live.Store(&next)
}

type trackState struct {
	inst sound.Instrument
	fx   []plugins.Processor
}

// NewEngine builds an engine for sr.
func NewEngine(sr int, reg *plugins.Registry) *Engine {
	e := &Engine{sr: sr, reg: reg, states: map[string]*trackState{}, sources: map[string]*Source{}, mon: NewMonitorRing(8)}
	e.loadErrs.Store([]string(nil))
	return e
}

// SetSampleRate changes the engine rate; the caller re-syncs afterwards.
func (e *Engine) SetSampleRate(sr int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.sr = sr
}

// SampleRate returns the engine rate.
func (e *Engine) SampleRate() int { return e.sr }

// SetBackend installs the output device.
func (e *Engine) SetBackend(b Backend) { e.backend = b }

// BackendName names the active output device.
func (e *Engine) BackendName() string {
	if e.backend == nil {
		return "none"
	}
	return e.backend.Name()
}

// Sources exposes loaded audio for the waveform views.
func (e *Engine) Source(path string) *Source {
	e.srcMu.Lock()
	defer e.srcMu.Unlock()
	return e.sources[path]
}

// Peaks returns a waveform overview for an audio reference.
func (e *Engine) Peaks(ref *model.AudioRef, sr int) []Peak {
	if ref == nil || ref.Path == "" {
		return nil
	}
	src, err := e.loadSource(ref.Path, sr)
	if err != nil {
		return nil
	}
	return src.Peaks
}

func (e *Engine) loadSource(path string, sr int) (*Source, error) {
	key := fmt.Sprintf("%s\x00%d", path, sr)
	e.srcMu.Lock()
	if s, ok := e.sources[key]; ok {
		e.srcMu.Unlock()
		return s, nil
	}
	e.srcMu.Unlock()
	src, err := ReadWAV(path)
	if err != nil {
		return nil, err
	}
	src = resampleTo(src, sr)
	src.BuildPeaks(1024)
	e.srcMu.Lock()
	e.sources[key] = src
	e.srcMu.Unlock()
	return src, nil
}

// clipSource returns the buffer a clip plays: the plain file, or a stretched and
// pitch-shifted variant cached under its parameters. The transform is offline
// work done at sync time, never in the audio callback.
func (e *Engine) clipSource(path string, sr int, stretch, pitch float64) (*Source, error) {
	if math.Abs(stretch-1) < 1e-6 && math.Abs(pitch) < 1e-6 {
		return e.loadSource(path, sr)
	}
	key := fmt.Sprintf("%s\x00%d\x00%.6f\x00%.6f", path, sr, stretch, pitch)
	e.srcMu.Lock()
	if s, ok := e.sources[key]; ok {
		e.srcMu.Unlock()
		return s, nil
	}
	e.srcMu.Unlock()
	base, err := e.loadSource(path, sr)
	if err != nil {
		return nil, err
	}
	data := dsp.Transform(base.Data, stretch, pitch)
	src := &Source{Path: path, SampleRate: sr, Channels: 2, Frames: int64(len(data) / 2), Data: data}
	src.BuildPeaks(1024)
	e.srcMu.Lock()
	e.sources[key] = src
	e.srcMu.Unlock()
	return src, nil
}

// takeLive swaps out the pending live notes. A note is heard once.
func (e *Engine) takeLive() []liveEvent {
	p := e.live.Swap(&[]liveEvent{})
	if p == nil {
		return nil
	}
	return *p
}

// Sync rebuilds the graph from p. When only mixer values changed the existing
// graph is updated in place through atomics, so a fader drag never cuts a note
// or reallocates the render buffers.
func (e *Engine) Sync(p *model.Project) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if p == nil {
		return
	}
	e.proj = p
	if p.SampleRate > 0 && p.SampleRate != e.sr {
		e.sr = p.SampleRate
	}
	sig := signature(p)
	if old := e.g.Load(); old != nil && old.sig == sig && old.sr == e.sr {
		old.update(p)
		return
	}
	g := e.build(p, true)
	g.sig = sig
	e.g.Store(g)
}

type f64 struct{ v atomic.Uint64 }

func newF64(x float64) *f64 {
	f := &f64{}
	f.Set(x)
	return f
}

func (f *f64) Set(x float64) { f.v.Store(math.Float64bits(x)) }
func (f *f64) Get() float64  { return math.Float64frombits(f.v.Load()) }

// signature captures everything that needs a new graph. Mixer values are not
// part of it: they travel through atomics.
func signature(p *model.Project) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d|%.3f|%d|%v|%.2f|%.2f|", p.SampleRate, p.BPM, p.TimeSigNum, p.Loop, p.Loop.Start, p.Loop.End)
	for _, t := range p.Tracks {
		fmt.Fprintf(&b, "T%s:%s:%s:%s:%d|", t.ID, t.Kind, t.ParentID, t.Instrument.Plugin, len(t.FX))
		for _, s := range t.Sends {
			fmt.Fprintf(&b, "S%s:%v|", s.Target, s.Pre)
		}
		for _, c := range t.Clips {
			fmt.Fprintf(&b, "C%s:%.3f:%.3f:%.3f:%d:%v:%.4f:%.3f|", c.ID, c.Start, c.Length, c.Offset, len(c.Notes), c.Loop, c.Stretch, c.Pitch)
		}
		for _, f := range t.FX {
			fmt.Fprintf(&b, "F%s:%s|", f.ID, f.Plugin)
		}
	}
	for _, f := range p.MasterFX {
		fmt.Fprintf(&b, "M%s:%s|", f.ID, f.Plugin)
	}
	return b.String()
}

func (g *graph) update(p *model.Project) {
	byID := make(map[string]*gtrack, len(g.tracks))
	for _, t := range g.tracks {
		byID[t.id] = t
	}
	for _, t := range p.Tracks {
		gt := byID[t.ID]
		if gt == nil {
			continue
		}
		gt.volume.Set(t.Volume)
		gt.pan.Set(t.Pan)
		gt.mute.Store(t.Mute)
		gt.solo.Store(t.Solo)
		gt.env.Store(&t.Automation)
		for i := range gt.fx {
			if i >= len(t.FX) {
				break
			}
			gt.fx[i].setSlot(t.FX[i])
		}
		if gt.inst != nil {
			for k, v := range t.Instrument.Params {
				gt.inst.SetParam(k, v)
			}
		}
		// Sends keep their atomics: the graph is rebuilt only when the send list
		// itself changes, not when a send fader moves.
		for i := range gt.sends {
			if i >= len(t.Sends) {
				break
			}
			gt.sends[i].level.Set(t.Sends[i].Level)
		}
	}
	for i := range g.masterFX {
		if i < len(p.MasterFX) {
			g.masterFX[i].setSlot(p.MasterFX[i])
		}
	}
	g.masterGain.Set(p.MasterGain)
	if g.metroLevel != nil {
		g.metroOn.Store(p.Metronome.Enabled)
		g.metroLevel.Set(p.Metronome.Level)
	}
}

// Project returns the last synced project.
func (e *Engine) Project() *model.Project {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.proj
}

func (e *Engine) build(p *model.Project, reuse bool) *graph {
	g := &graph{
		sr:         e.sr,
		bpm:        p.BPM,
		spb:        float64(e.sr) * 60 / math.Max(p.BPM, 1),
		lengthBeat: p.Length(),
		loopOn:     p.Loop.Enabled,
		loopStart:  p.Loop.Start,
		loopEnd:    p.Loop.End,
	}
	g.masterGain = newF64(p.MasterGain)
	g.mon = e.mon
	g.monOn.Store(e.monOn.Load())
	g.metroOn.Store(p.Metronome.Enabled)
	g.metroLevel = newF64(p.Metronome.Level)
	g.metroNum = p.TimeSigNum
	if g.metroNum <= 0 {
		g.metroNum = 4
	}
	g.clickHi = clickSample(g.sr, 1760, 0.34)
	g.clickLo = clickSample(g.sr, 1100, 0.2)
	g.clickIdx = -1
	if g.loopEnd <= g.loopStart {
		g.loopEnd = g.loopStart + 4
	}
	errs := []string{}
	busIndex := map[string]int{}
	for i, t := range p.Tracks {
		if t.Kind == model.TrackBus {
			busIndex[t.ID] = i
		}
	}
	for _, t := range p.Tracks {
		gt := &gtrack{
			id: t.ID, name: t.Name, kind: t.Kind,
			volume: newF64(t.Volume), pan: newF64(t.Pan),
			parent: -1,
		}
		gt.mute.Store(t.Mute)
		gt.solo.Store(t.Solo)
		env := t.Automation
		gt.env.Store(&env)
		if idx, ok := busIndex[t.ParentID]; ok {
			gt.parent = idx
		}
		if t.Kind == model.TrackMIDI {
			st := e.states[t.ID]
			if reuse && st != nil && st.inst != nil {
				gt.inst = st.inst
			} else {
				inst := sound.NewInstrument(t.Instrument.Plugin)
				inst.Prepare(g.sr)
				for k, v := range t.Instrument.Params {
					inst.SetParam(k, v)
				}
				gt.inst = inst
				if !reuse {
					gt.inst = inst
				}
			}
			if gt.inst != nil {
				gt.inst.Prepare(g.sr)
			}
		}
		for _, c := range t.Clips {
			gc := &gclip{
				start: c.Start, length: c.Length, offset: c.Offset,
				gain: c.Gain, fadeIn: c.FadeIn, fadeOut: c.FadeOut, loop: c.Loop,
				kind: c.Kind, stretch: c.Stretch, pitch: c.Pitch,
			}
			if gc.gain == 0 {
				gc.gain = 1
			}
			if gc.stretch <= 0 {
				gc.stretch = 1
			}
			if c.Kind == model.ClipAudio && c.Audio != nil && c.Audio.Path != "" {
				src, err := e.clipSource(c.Audio.Path, g.sr, gc.stretch, gc.pitch)
				if err != nil {
					errs = append(errs, fmt.Sprintf("%s: %v", c.Audio.Name, err))
				} else {
					gc.src = src
				}
			}
			if c.Kind == model.ClipMIDI {
				gc.notes = append([]model.Note(nil), c.Notes...)
				sort.SliceStable(gc.notes, func(i, j int) bool { return gc.notes[i].Start < gc.notes[j].Start })
			}
			gt.clips = append(gt.clips, gc)
		}
		for i, slot := range t.FX {
			gt.fx = append(gt.fx, e.node(t.ID, i, slot))
		}
		// A send targets a bus, and a bus does not send to itself. Anything else
		// is a project error worth naming rather than a silent no-op.
		for _, s := range t.Sends {
			if t.Kind == model.TrackBus {
				// Buses are mixed after tracks; a bus-to-bus send would depend on
				// track order and land a block late. Refuse it by name.
				errs = append(errs, fmt.Sprintf("%s: a bus cannot send to %q", t.Name, s.Target))
				continue
			}
			idx, ok := busIndex[s.Target]
			if !ok {
				errs = append(errs, fmt.Sprintf("%s: send to %q which is not a bus", t.Name, s.Target))
				continue
			}
			if idx == gt.parent {
				// Already routed there as the parent: a second send at full level
				// would silently double the track.
				errs = append(errs, fmt.Sprintf("%s: send duplicates its parent bus %q", t.Name, s.Target))
			}
			gt.sends = append(gt.sends, gsend{target: idx, pre: s.Pre, level: newF64(s.Level)})
		}
		gt.buf = make([]float32, 4096*2)
		g.tracks = append(g.tracks, gt)
	}
	for i, slot := range p.MasterFX {
		g.masterFX = append(g.masterFX, e.node("master", i, slot))
	}
	if reuse {
		for _, t := range g.tracks {
			st := &trackState{}
			if old := e.states[t.id]; old != nil {
				st = old
			}
			if t.inst != nil {
				st.inst = t.inst
			}
			st.fx = nil
			for _, n := range t.fx {
				st.fx = append(st.fx, n.proc)
			}
			e.states[t.id] = st
		}
	}
	g.errs = errs
	e.loadErrs.Store(errs)
	return g
}

func (e *Engine) node(trackID string, index int, slot model.FXSlot) *fxNode {
	d, ok := e.reg.Get(slot.Plugin)
	if !ok {
		return &fxNode{missing: slot.Plugin, mix: newF64(1), plugin: slot.Plugin}
	}
	var proc plugins.Processor
	old := e.states[trackID]
	if old != nil && index < len(old.fx) && old.fx[index] != nil {
		proc = old.fx[index]
	} else if p, err := d.New(); err == nil {
		proc = p
	} else {
		return &fxNode{missing: slot.Plugin + ": " + err.Error(), mix: newF64(1), plugin: slot.Plugin}
	}
	mix := slot.Mix
	if mix <= 0 {
		mix = 1
	}
	n := &fxNode{proc: proc, plugin: slot.Plugin, mix: newF64(mix), dry: make([]float32, 4096*2)}
	proc.Prepare(e.sr)
	n.setSlot(slot)
	return n
}

// setSlot applies a slot's parameters without touching the audio graph.
func (n *fxNode) setSlot(slot model.FXSlot) {
	params := slot.Params
	n.params.Store(&params)
	mix := slot.Mix
	if mix <= 0 {
		mix = 1
	}
	n.mix.Set(mix)
	n.bypass.Store(slot.Bypass)
}

// LoadErrors lists audio files or plugins that failed during the last Sync.
func (e *Engine) LoadErrors() []string {
	return e.loadErrs.Load().([]string)
}

type graph struct {
	sr         int
	bpm        float64
	spb        float64
	sig        string
	tracks     []*gtrack
	masterFX   []*fxNode
	masterGain *f64
	lengthBeat float64
	loopOn     bool
	loopStart  float64
	loopEnd    float64
	errs       []string

	// The metronome is a monitor: it is mixed after the master fader and never
	// rendered offline. clickIdx is audio-thread only; the switches are atomics
	// so toggling it never rebuilds the graph mid-note.
	metroOn    atomic.Bool
	metroLevel *f64
	metroNum   int
	clickHi    []float32
	clickLo    []float32
	clickIdx   int
	clickIsHi  bool
	// live is the block's snapshot of external notes, set by the engine before
	// render and read by the track loop. It is owned by the audio thread.
	live []liveEvent
	// mon is the input monitoring ring; monOn is the switch, kept atomic so
	// toggling it does not rebuild the graph.
	mon   *MonitorRing
	monOn atomic.Bool
}

type gtrack struct {
	id     string
	name   string
	kind   model.TrackKind
	volume *f64
	pan    *f64
	mute   atomic.Bool
	solo   atomic.Bool
	parent int
	clips  []*gclip
	fx     []*fxNode
	sends  []gsend
	inst   sound.Instrument
	env    atomic.Pointer[map[string]*model.Envelope]
	buf    []float32
	pre    []float32 // pre-fader tap, only filled when a pre send exists
	events []noteEvent
	peakL  atomic.Uint32
	peakR  atomic.Uint32
}

// gsend is an aux send to a bus. Level lives behind an atomic pointer so a fader
// move on a send never rebuilds the graph; a new or retargeted send changes the
// signature and does.
type gsend struct {
	target int
	pre    bool
	level  *f64
}

type gclip struct {
	kind            model.ClipKind
	start, length   float64
	offset          float64
	gain            float64
	fadeIn, fadeOut float64
	loop            bool
	stretch         float64
	pitch           float64
	src             *Source
	notes           []model.Note
}

type fxNode struct {
	proc    plugins.Processor
	plugin  string
	params  atomic.Pointer[map[string]float64]
	mix     *f64
	bypass  atomic.Bool
	dry     []float32
	missing string
}

type noteEvent struct {
	frame int64
	off   bool
	key   int
	vel   float64
}

// Play starts the output device from the current position.
func (e *Engine) Play() error {
	if e.playing.Load() {
		return nil
	}
	if e.backend == nil {
		return errors.New("no audio device")
	}
	e.finished.Store(false)
	e.resetStates()
	if err := e.backend.Start(e.sr, e.renderBlock); err != nil {
		return err
	}
	e.playing.Store(true)
	return nil
}

// Pause stops the device but keeps the playhead.
func (e *Engine) Pause() {
	if !e.playing.Load() {
		return
	}
	e.backend.Stop()
	e.playing.Store(false)
}

// Stop pauses and rewinds to the loop start (or zero).
func (e *Engine) Stop() {
	e.Pause()
	e.Seek(0)
}

// Playing reports the transport state.
func (e *Engine) Playing() bool { return e.playing.Load() }

// Finished reports that playback ran past the project end.
func (e *Engine) Finished() bool { return e.finished.Load() }

// ClearFinished resets the end-of-project flag.
func (e *Engine) ClearFinished() { e.finished.Store(false) }

// Seek moves the playhead to a beat.
func (e *Engine) Seek(beat float64) {
	g := e.g.Load()
	spb := 60 * float64(e.sr)
	bpm := 120.0
	if g != nil {
		spb = g.spb
		bpm = g.bpm
	}
	_ = bpm
	frame := int64(beat * spb)
	if frame < 0 {
		frame = 0
	}
	e.pos.Store(frame)
	e.resetStates()
}

// Beat returns the playhead in project beats.
func (e *Engine) Beat() float64 {
	g := e.g.Load()
	if g == nil {
		return 0
	}
	return float64(e.pos.Load()) / g.spb
}

// Frame returns the playhead in frames.
func (e *Engine) Frame() int64 { return e.pos.Load() }

// Levels returns the last block's peak per channel.
func (e *Engine) Levels() (float32, float32) {
	return math.Float32frombits(e.levels[0].Load()), math.Float32frombits(e.levels[1].Load())
}

// TrackLevel returns a track's last block peak, for the mixer meters.
func (e *Engine) TrackLevel(id string) (float32, float32) {
	g := e.g.Load()
	if g == nil {
		return 0, 0
	}
	for _, t := range g.tracks {
		if t.id == id {
			return math.Float32frombits(t.peakL.Load()), math.Float32frombits(t.peakR.Load())
		}
	}
	return 0, 0
}

func (e *Engine) resetStates() {
	for _, st := range e.states {
		if st.inst != nil {
			st.inst.Reset()
		}
		for _, fx := range st.fx {
			if fx != nil {
				fx.Reset()
			}
		}
	}
}

func (e *Engine) renderBlock(out []float32, frames int) {
	g := e.g.Load()
	if g == nil {
		clear(out)
		return
	}
	start := e.pos.Load()
	g.live = e.takeLive()
	end := e.renderInto(g, start, frames, out)
	e.pos.Store(end)
	l := meter(out[:frames*2])
	e.levels[0].Store(math.Float32bits(l))
	e.levels[1].Store(math.Float32bits(l))
	if !g.loopOn {
		limit := int64(g.lengthBeat*g.spb) + int64(g.sr)
		if end > limit {
			e.finished.Store(true)
		}
	}
}

// renderInto renders frames at start, following the loop, and returns the new
// playhead.
func (e *Engine) renderInto(g *graph, start int64, frames int, out []float32) int64 {
	written := 0
	pos := start
	for written < frames {
		chunk := frames - written
		if g.loopOn {
			if pos >= int64(g.loopEnd*g.spb) {
				pos = int64(g.loopStart * g.spb)
				g.clickIdx = -1
			}
			remain := int64(g.loopEnd*g.spb) - pos
			if int64(chunk) > remain {
				chunk = int(remain)
			}
		}
		if chunk <= 0 {
			pos = int64(g.loopStart * g.spb)
			g.clickIdx = -1
			continue
		}
		g.render(pos, chunk, out[written*2:(written+chunk)*2])
		written += chunk
		pos += int64(chunk)
		if g.loopOn && pos >= int64(g.loopEnd*g.spb) {
			pos = int64(g.loopStart * g.spb)
			// The click that was sounding at the loop end dies with the wrap:
			// otherwise its tail plays under the loop-start downbeat.
			g.clickIdx = -1
		}
	}
	return pos
}

func (g *graph) render(start int64, frames int, out []float32) {
	if frames <= 0 {
		return
	}
	g.ensureBuffers(frames)
	clear(out[:frames*2])
	soloActive := false
	for _, t := range g.tracks {
		if t.solo.Load() && t.kind != model.TrackBus {
			soloActive = true
			break
		}
	}
	// Clear bus buffers first: buses collect from plain tracks below.
	for _, t := range g.tracks {
		if t.kind == model.TrackBus {
			clear(t.buf[:frames*2])
		}
	}
	for _, t := range g.tracks {
		if t.kind == model.TrackBus {
			continue
		}
		if t.mute.Load() || (soloActive && !t.solo.Load()) {
			t.peakL.Store(0)
			t.peakR.Store(0)
			continue
		}
		t.applyLive(g.live)
		t.render(g, start, frames)
		t.applyFX(g, frames)
		if t.hasPreSend() {
			// Tap after the inserts, before the fader: that is what "pre" means
			// to a send, and doing it here keeps the post path unchanged.
			if len(t.pre) < frames*2 {
				t.pre = make([]float32, frames*2)
			}
			copy(t.pre[:frames*2], t.buf[:frames*2])
		}
		t.level(g, start, frames)
		t.send(g, frames)
		t.mixTo(g, frames, out)
	}
	for _, t := range g.tracks {
		if t.kind != model.TrackBus {
			continue
		}
		t.applyFX(g, frames)
		t.level(g, start, frames)
		t.mixTo(g, frames, out)
	}
	for _, n := range g.masterFX {
		n.process(out, frames, g)
	}
	gain := float32(g.masterGain.Get())
	if gain == 0 {
		gain = 0.8
	}
	for i := 0; i < frames*2; i++ {
		out[i] *= gain
	}
	if g.metroOn.Load() {
		g.renderClicks(start, frames, out)
	}
	if g.monOn.Load() {
		// Monitoring sits at the very end, after the master fader and the click:
		// what the player hears is what they played, at the level they set.
		g.mon.Pull(out, frames)
	}
}

// applyLive fires the block's external notes into this track's instrument.
// Releasing first means a quickly repeated key does not stack.
func (t *gtrack) applyLive(live []liveEvent) {
	if len(live) == 0 || t.inst == nil {
		return
	}
	for _, ev := range live {
		if ev.track != t.id || !ev.off {
			continue
		}
		t.inst.NoteOff(ev.key)
	}
	for _, ev := range live {
		if ev.track != t.id || ev.off {
			continue
		}
		vel := ev.vel
		if vel <= 0 {
			vel = 0.8
		}
		t.inst.NoteOn(ev.key, vel)
	}
}

func (g *graph) ensureBuffers(frames int) {
	n := frames * 2
	for _, t := range g.tracks {
		if len(t.buf) < n {
			t.buf = make([]float32, n)
		}
	}
	for _, t := range g.tracks {
		for _, f := range t.fx {
			if len(f.dry) < n {
				f.dry = make([]float32, n)
			}
		}
	}
	for _, f := range g.masterFX {
		if len(f.dry) < n {
			f.dry = make([]float32, n)
		}
	}
}

func (t *gtrack) level(g *graph, start int64, frames int) {
	vol, pan := t.volume.Get(), t.pan.Get()
	beat := float64(start) / g.spb
	if env := t.env.Load(); env != nil {
		if v, ok := (*env)["volume"].Value(beat); ok {
			vol = v
		}
		if v, ok := (*env)["pan"].Value(beat); ok {
			pan = v
		}
	}
	lg, rg := dsp.PanGains(pan)
	v := float32(vol)
	var pl, pr float32
	for i := 0; i < frames; i++ {
		l := t.buf[i*2] * v * float32(lg)
		r := t.buf[i*2+1] * v * float32(rg)
		t.buf[i*2] = l
		t.buf[i*2+1] = r
		if a := float32(math.Abs(float64(l))); a > pl {
			pl = a
		}
		if a := float32(math.Abs(float64(r))); a > pr {
			pr = a
		}
	}
	t.peakL.Store(math.Float32bits(pl))
	t.peakR.Store(math.Float32bits(pr))
}

func (t *gtrack) mixTo(g *graph, frames int, out []float32) {
	if t.parent >= 0 && t.parent < len(g.tracks) {
		dst := g.tracks[t.parent].buf
		for i := 0; i < frames*2; i++ {
			dst[i] += t.buf[i]
		}
		return
	}
	for i := 0; i < frames*2; i++ {
		out[i] += t.buf[i]
	}
}

func (t *gtrack) hasPreSend() bool {
	for _, s := range t.sends {
		if s.pre && s.level.Get() > 0 {
			return true
		}
	}
	return false
}

// send copies the track into every bus it feeds. Post-send reads the fader
// output; pre-send reads the tap taken before the fader. The source is never
// changed, so a send adds a path, not a division of the existing one.
func (t *gtrack) send(g *graph, frames int) {
	if len(t.sends) == 0 {
		return
	}
	for _, s := range t.sends {
		if s.target < 0 || s.target >= len(g.tracks) {
			continue
		}
		lvl := s.level.Get()
		if lvl <= 0 {
			continue
		}
		src := t.buf
		if s.pre {
			if len(t.pre) < frames*2 {
				continue
			}
			src = t.pre
		}
		dst := g.tracks[s.target].buf
		l := float32(lvl)
		for i := 0; i < frames*2; i++ {
			dst[i] += src[i] * l
		}
	}
}

func (t *gtrack) render(g *graph, start int64, frames int) {
	buf := t.buf[:frames*2]
	clear(buf)
	if t.inst != nil {
		t.renderMIDI(g, start, frames, buf)
	}
	var audioBuf []float32
	for _, c := range t.clips {
		if c.kind != model.ClipAudio || c.src == nil {
			continue
		}
		if audioBuf == nil {
			audioBuf = make([]float32, frames*2)
		}
		clear(audioBuf)
		c.renderAudio(g, start, frames, audioBuf)
		for i := 0; i < frames*2; i++ {
			buf[i] += audioBuf[i]
		}
	}
}

func (t *gtrack) applyFX(g *graph, frames int) {
	for _, n := range t.fx {
		n.process(t.buf[:frames*2], frames, g)
	}
}

func (n *fxNode) process(buf []float32, frames int, g *graph) {
	if n.proc == nil || frames <= 0 || n.bypass.Load() {
		return
	}
	ctx := plugins.Context{SampleRate: 48000, BPM: 120, Frames: frames}
	if g != nil {
		ctx.SampleRate = float64(g.sr)
		ctx.BPM = g.bpm
	}
	if params := n.params.Load(); params != nil {
		for k, v := range *params {
			n.proc.SetParam(k, v)
		}
	}
	mix := n.mix.Get()
	if mix >= 0.999 {
		n.proc.Process(buf, frames, ctx)
		return
	}
	if len(n.dry) < frames*2 {
		n.dry = make([]float32, frames*2)
	}
	copy(n.dry[:frames*2], buf[:frames*2])
	n.proc.Process(buf, frames, ctx)
	mixF := float32(mix)
	for i := 0; i < frames*2; i++ {
		buf[i] = n.dry[i]*(1-mixF) + buf[i]*mixF
	}
}

func (c *gclip) renderAudio(g *graph, start int64, frames int, out []float32) {
	if c.src == nil || c.src.Frames == 0 || c.length <= 0 {
		return
	}
	clipStart := int64(c.start * g.spb)
	clipEnd := int64((c.start + c.length) * g.spb)
	from := start
	if from < clipStart {
		from = clipStart
	}
	to := start + int64(frames)
	if to > clipEnd {
		to = clipEnd
	}
	if from >= to {
		return
	}
	srcLen := c.src.Frames
	offFrames := int64(c.offset * g.spb)
	spb := g.spb
	for f := from; f < to; f++ {
		// The source handed to a clip is already stretched and transposed by
		// clipSource, so playback is a straight read. Doing the ratio here would
		// stretch the audio a second time and drop its pitch.
		srcPos := f - clipStart + offFrames
		if srcPos < 0 {
			continue
		}
		if c.loop {
			if srcLen > 0 {
				srcPos %= srcLen
			}
		} else if srcPos >= srcLen {
			continue
		}
		if srcPos >= srcLen {
			continue
		}
		beat := float64(f) / spb
		fade := 1.0
		into := beat - c.start
		if c.fadeIn > 0 && into < c.fadeIn {
			fade *= into / c.fadeIn
		}
		left := c.length - into
		if c.fadeOut > 0 && left < c.fadeOut {
			fade *= left / c.fadeOut
		}
		if fade < 0 {
			fade = 0
		}
		gain := float32(c.gain * fade)
		i := int(f - start)
		out[i*2] += c.src.Data[srcPos*2] * gain
		out[i*2+1] += c.src.Data[srcPos*2+1] * gain
	}
}

func (t *gtrack) renderMIDI(g *graph, start int64, frames int, out []float32) {
	t.events = t.events[:0]
	blockEnd := start + int64(frames)
	for _, c := range t.clips {
		if c.kind != model.ClipMIDI || len(c.notes) == 0 {
			continue
		}
		clipStart := int64(c.start * g.spb)
		clipEnd := int64((c.start + c.length) * g.spb)
		for _, n := range c.notes {
			on := clipStart + int64(n.Start*g.spb)
			off := on + int64(n.Length*g.spb)
			if off > clipEnd {
				off = clipEnd
			}
			if on >= blockEnd || off <= start {
				if !(on < start && off > start) {
					continue
				}
			}
			vel := n.Vel
			if vel <= 0 {
				vel = 0.8
			}
			if on < start {
				// Playhead landed inside the note: start it now, release on time.
				t.events = append(t.events, noteEvent{frame: start, key: n.Key, vel: vel})
			} else {
				t.events = append(t.events, noteEvent{frame: on, key: n.Key, vel: vel})
			}
			if off > start {
				t.events = append(t.events, noteEvent{frame: off, off: true, key: n.Key})
			}
		}
	}
	sort.SliceStable(t.events, func(i, j int) bool {
		if t.events[i].frame == t.events[j].frame {
			return t.events[i].off && !t.events[j].off
		}
		return t.events[i].frame < t.events[j].frame
	})
	pos := 0
	for _, ev := range t.events {
		off := int(ev.frame - start)
		if off < 0 {
			off = 0
		}
		if off > frames {
			off = frames
		}
		if off > pos {
			t.inst.Render(out[pos*2:], off-pos)
			pos = off
		}
		if ev.off {
			t.inst.NoteOff(ev.key)
		} else {
			t.inst.NoteOn(ev.key, ev.vel)
		}
	}
	if pos < frames {
		t.inst.Render(out[pos*2:], frames-pos)
	}
}

// RenderOffline renders a beat range to a WAV file without touching playback.
func RenderOffline(p *model.Project, reg *plugins.Registry, fromBeat, toBeat float64, path string) (time float64, err error) {
	sr := p.SampleRate
	if sr <= 0 {
		sr = 48000
	}
	e := NewEngine(sr, reg)
	g := e.build(p, false)
	// A click is a monitor. It must never reach a delivered file, so the offline
	// graph runs with the metronome off regardless of the project flag.
	g.metroOn.Store(false)
	g.monOn.Store(false)
	g.clickIdx = -1
	start := int64(fromBeat * g.spb)
	end := int64(toBeat * g.spb)
	if end <= start {
		return 0, errors.New("empty render range")
	}
	if end-start > int64(sr)*60*20 {
		return 0, errors.New("render range too long (max 20 minutes)")
	}
	frames := int(end - start)
	out := make([]float32, frames*2)
	block := 1024
	for i := 0; i < frames; i += block {
		n := block
		if i+n > frames {
			n = frames - i
		}
		g.render(start+int64(i), n, out[i*2:(i+n)*2])
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	if err := WriteWAV(path, out, sr); err != nil {
		return 0, err
	}
	return float64(frames) / float64(sr), nil
}
