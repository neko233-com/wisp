// Package sound holds Wisp's built-in instruments: a subtractive synth and a
// drum kit. They implement Instrument so the audio graph can host plugins and
// generators behind one interface.
package sound

import (
	"math"

	"github.com/neko233-com/wisp/internal/dsp"
)

// Instrument renders notes into a stereo buffer.
type Instrument interface {
	Prepare(sr int)
	NoteOn(key int, vel float64)
	NoteOff(key int)
	// Render adds its output into the interleaved stereo buffer.
	Render(buf []float32, frames int)
	Reset()
	Params() map[string]float64
	SetParam(id string, v float64)
	ParamSpecs() []ParamSpec
}

// ParamSpec describes one knob.
type ParamSpec struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Min     float64 `json:"min"`
	Max     float64 `json:"max"`
	Default float64 `json:"default"`
	Unit    string  `json:"unit,omitempty"`
	Step    float64 `json:"step,omitempty"`
}

// Synth is a polyphonic subtractive synthesizer: two detuned oscillators, a
// sub, noise, a resonant lowpass with its own envelope, and an amp envelope.
type Synth struct {
	sr     float64
	params map[string]float64
	voices [24]*voice
	age    uint64
}

type voice struct {
	active   bool
	key      int
	vel      float64
	phase1   float64
	phase2   float64
	phaseSub float64
	inc1     float64
	inc2     float64
	incSub   float64
	amp      dsp.ADSR
	fenv     dsp.ADSR
	filter   dsp.SVF
	pan      float64
}

// NewSynth returns a synth with the default patch.
func NewSynth() *Synth {
	s := &Synth{params: map[string]float64{
		"wave": 0, "detune": 0.12, "mix": 0.35, "sub": 0.3, "noise": 0.0,
		"cutoff": 2400, "reso": 0.7, "envamt": 0.55, "attack": 0.006,
		"decay": 0.25, "sustain": 0.55, "release": 0.22, "chorus": 0.15,
		"gain": 0.7, "octave": 0, "glide": 0,
	}}
	for i := range s.voices {
		s.voices[i] = &voice{}
	}
	return s
}

// ParamSpecs lists the synth's knobs.
func (s *Synth) ParamSpecs() []ParamSpec {
	return []ParamSpec{
		{ID: "wave", Name: "Wave", Min: 0, Max: 3, Default: 0, Step: 1},
		{ID: "detune", Name: "Detune", Min: 0, Max: 1, Default: 0.12},
		{ID: "mix", Name: "Osc Mix", Min: 0, Max: 1, Default: 0.35},
		{ID: "sub", Name: "Sub", Min: 0, Max: 1, Default: 0.3},
		{ID: "noise", Name: "Noise", Min: 0, Max: 1, Default: 0},
		{ID: "cutoff", Name: "Cutoff", Min: 60, Max: 16000, Default: 2400, Unit: "Hz"},
		{ID: "reso", Name: "Resonance", Min: 0.1, Max: 8, Default: 0.7},
		{ID: "envamt", Name: "Env Amt", Min: 0, Max: 1, Default: 0.55},
		{ID: "attack", Name: "Attack", Min: 0.001, Max: 2, Default: 0.006, Unit: "s"},
		{ID: "decay", Name: "Decay", Min: 0.005, Max: 3, Default: 0.25, Unit: "s"},
		{ID: "sustain", Name: "Sustain", Min: 0, Max: 1, Default: 0.55},
		{ID: "release", Name: "Release", Min: 0.01, Max: 5, Default: 0.22, Unit: "s"},
		{ID: "gain", Name: "Gain", Min: 0, Max: 1.5, Default: 0.7},
		{ID: "octave", Name: "Octave", Min: -2, Max: 2, Default: 0, Step: 1},
	}
}

// Params returns a copy of the current patch.
func (s *Synth) Params() map[string]float64 {
	out := make(map[string]float64, len(s.params))
	for k, v := range s.params {
		out[k] = v
	}
	return out
}

// SetParam sets one knob.
func (s *Synth) SetParam(id string, v float64) { s.params[id] = v }

// Param reads one knob.
func (s *Synth) Param(id string) float64 { return s.params[id] }

// Prepare sets the sample rate.
func (s *Synth) Prepare(sr int) { s.sr = float64(sr) }

// Reset silences all voices.
func (s *Synth) Reset() {
	for _, v := range s.voices {
		v.active = false
	}
}

// NoteOn starts a voice, stealing the oldest when full.
func (s *Synth) NoteOn(key int, vel float64) {
	var pick *voice
	for _, v := range s.voices {
		if !v.active {
			pick = v
			break
		}
	}
	if pick == nil {
		pick = s.voices[0]
		for _, v := range s.voices {
			if v.amp.Idle() {
				pick = v
				break
			}
		}
	}
	oct := int(s.params["octave"])
	f := dsp.MidiFreq(key + oct*12)
	det := s.params["detune"] * 0.03
	pick.active = true
	pick.key = key
	pick.vel = vel
	pick.phase1 = 0
	pick.phase2 = 0.25
	pick.phaseSub = 0
	pick.inc1 = f * (1 + det) / s.sr
	pick.inc2 = f * (1 - det) / s.sr
	pick.incSub = f * 0.5 / s.sr
	pick.filter.Reset()
	pick.amp.Set(s.params["attack"], s.params["decay"], s.params["sustain"], s.params["release"])
	pick.amp.NoteOn()
	pick.fenv.Set(0.002, s.params["decay"], 0, s.params["release"])
	pick.fenv.NoteOn()
	pick.pan = 0
	s.age++
}

// NoteOff releases matching voices.
func (s *Synth) NoteOff(key int) {
	for _, v := range s.voices {
		if v.active && v.key == key {
			v.amp.NoteOff()
			v.fenv.NoteOff()
		}
	}
}

func (s *Synth) osc(phase, inc float64, wave float64) float64 {
	dt := inc
	switch int(wave) {
	case 1: // square
		v := 1.0
		if phase < 0.5 {
			v = -1
		}
		return v + dsp.PolyBLEP(phase, dt) - dsp.PolyBLEP(math.Mod(phase+0.5, 1), dt)
	case 2: // sine
		return math.Sin(2 * math.Pi * phase)
	case 3: // triangle
		return 4*math.Abs(phase-0.5) - 1
	default: // saw
		return 2*phase - 1 - dsp.PolyBLEP(phase, dt)
	}
}

// Render adds the synth's voices into buf.
func (s *Synth) Render(buf []float32, frames int) {
	gain := s.params["gain"] * 0.35
	cutBase := s.params["cutoff"]
	reso := s.params["reso"]
	envAmt := s.params["envamt"]
	wave := s.params["wave"]
	mix := s.params["mix"]
	sub := s.params["sub"]
	noiseAmt := s.params["noise"]
	var noise dsp.XorShift
	noise.S = 0x2545f4914f6cdd1d
	for _, v := range s.voices {
		if !v.active {
			continue
		}
		for i := 0; i < frames; i++ {
			a := v.amp.Process(s.sr)
			if a <= 0 && v.amp.Idle() {
				v.active = false
				break
			}
			fe := v.fenv.Process(s.sr)
			cut := cutBase * (1 + envAmt*fe*6)
			o1 := s.osc(v.phase1, v.inc1, wave)
			o2 := s.osc(v.phase2, v.inc2, wave)
			sv := s.osc(v.phaseSub, v.incSub, 2)
			sig := o1*(1-mix) + o2*mix + sv*sub + noise.Next()*noiseAmt
			sig *= v.vel * gain * a
			lp, _, _ := v.filter.Process(sig, cut, reso, s.sr)
			v.phase1 += v.inc1
			if v.phase1 >= 1 {
				v.phase1--
			}
			v.phase2 += v.inc2
			if v.phase2 >= 1 {
				v.phase2--
			}
			v.phaseSub += v.incSub
			if v.phaseSub >= 1 {
				v.phaseSub--
			}
			out := float32(lp)
			buf[i*2] += out
			buf[i*2+1] += out
		}
	}
}
