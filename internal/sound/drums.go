package sound

import (
	"math"

	"github.com/neko233-com/wisp/internal/dsp"
)

// DrumKit is a synthesized drum machine. MIDI keys follow General MIDI:
// 36 kick, 38 snare, 39 clap, 42 closed hat, 45 low tom, 46 open hat,
// 49 crash, 51 ride, 37 rim.
type DrumKit struct {
	sr     float64
	params map[string]float64
	voices [20]*drumVoice
}

type drumVoice struct {
	active bool
	kind   int
	t      float64
	phase  float64
	inc    float64
	env    float64
	decay  float64
	noise  dsp.XorShift
	hp     float64
	hpLast float64
	pan    float64
}

// NewDrumKit returns a kit with the default tuning.
func NewDrumKit() *DrumKit {
	k := &DrumKit{params: map[string]float64{
		"gain": 0.9, "tune": 0, "decay": 1, "snap": 0.4, "reverbSend": 0,
	}}
	for i := range k.voices {
		k.voices[i] = &drumVoice{}
	}
	return k
}

// ParamSpecs lists the kit's knobs.
func (k *DrumKit) ParamSpecs() []ParamSpec {
	return []ParamSpec{
		{ID: "gain", Name: "Gain", Min: 0, Max: 1.5, Default: 0.9},
		{ID: "tune", Name: "Tune", Min: -12, Max: 12, Default: 0, Step: 1, Unit: "st"},
		{ID: "decay", Name: "Decay", Min: 0.2, Max: 3, Default: 1},
		{ID: "snap", Name: "Snap", Min: 0, Max: 1, Default: 0.4},
	}
}

// Params returns a copy of the kit's settings.
func (k *DrumKit) Params() map[string]float64 {
	out := make(map[string]float64, len(k.params))
	for kk, v := range k.params {
		out[kk] = v
	}
	return out
}

// SetParam sets one knob.
func (k *DrumKit) SetParam(id string, v float64) { k.params[id] = v }

// Param reads one knob.
func (k *DrumKit) Param(id string) float64 { return k.params[id] }

// Prepare sets the sample rate.
func (k *DrumKit) Prepare(sr int) { k.sr = float64(sr) }

// Reset silences the kit.
func (k *DrumKit) Reset() {
	for _, v := range k.voices {
		v.active = false
	}
}

// NoteOn triggers a drum.
func (k *DrumKit) NoteOn(key int, vel float64) {
	var pick *drumVoice
	for _, v := range k.voices {
		if !v.active {
			pick = v
			break
		}
	}
	if pick == nil {
		pick = k.voices[0]
	}
	kind := key
	pick.active = true
	pick.kind = kind
	pick.t = 0
	pick.phase = 0
	pick.env = vel
	pick.noise.S = uint64(key)*6364136223846793005 + 1442695040888963407
	pick.hp, pick.hpLast = 0, 0
	dec := k.params["decay"]
	switch kind {
	case 36, 35: // kick
		pick.inc = 150 / k.sr
		pick.decay = 0.42 * dec
	case 38, 40: // snare
		pick.inc = 190 / k.sr
		pick.decay = 0.2 * dec
	case 39: // clap
		pick.inc = 0
		pick.decay = 0.24 * dec
	case 42: // closed hat
		pick.inc = 0
		pick.decay = 0.05 * dec
	case 46: // open hat
		pick.inc = 0
		pick.decay = 0.34 * dec
	case 45: // low tom
		pick.inc = 120 / k.sr
		pick.decay = 0.3 * dec
	case 49: // crash
		pick.inc = 0
		pick.decay = 1.4 * dec
	case 51: // ride
		pick.inc = 0
		pick.decay = 0.9 * dec
	case 37: // rim
		pick.inc = 800 / k.sr
		pick.decay = 0.045 * dec
	default:
		pick.inc = 220 / k.sr
		pick.decay = 0.2 * dec
	}
}

// NoteOff is a no-op for the kit.
func (k *DrumKit) NoteOff(key int) {}

func (k *DrumKit) kick(v *drumVoice) float64 {
	f := 48 + 120*v.env*v.env*math.Exp(-v.t*14)
	v.phase += f / k.sr
	v.phase -= math.Floor(v.phase)
	s := math.Sin(2*math.Pi*v.phase) * math.Exp(-v.t/0.18)
	s += v.noise.Next() * 0.25 * math.Exp(-v.t*90)
	return s
}

func (k *DrumKit) snare(v *drumVoice) float64 {
	v.phase += 180 / k.sr
	v.phase -= math.Floor(v.phase)
	tone := math.Sin(2*math.Pi*v.phase) * math.Exp(-v.t*22) * 0.5
	n := v.noise.Next()
	hp := n - v.hpLast + 0.92*v.hp
	v.hpLast = n
	v.hp = hp
	snap := (1 - k.params["snap"]*0.4)
	return tone*0.5 + hp*math.Exp(-v.t/0.13)*0.7*snap
}

func (k *DrumKit) hat(v *drumVoice, open bool) float64 {
	n := v.noise.Next()
	hp := n - v.hpLast + 0.6*v.hp
	v.hpLast = n
	v.hp = hp
	d := 0.05
	if open {
		d = 0.3
	}
	return hp * math.Exp(-v.t/d) * 0.35
}

func (k *DrumKit) clap(v *drumVoice) float64 {
	burst := 0.0
	for i := 0; i < 3; i++ {
		start := float64(i) * 0.012
		d := v.t - start
		if d >= 0 && d < 0.02 {
			burst += math.Exp(-d * 160)
		}
	}
	tail := math.Exp(-v.t / 0.18)
	n := v.noise.Next()
	hp := n - v.hpLast + 0.75*v.hp
	v.hpLast = n
	v.hp = hp
	return hp * (burst*0.5 + tail*0.3)
}

func (k *DrumKit) tom(v *drumVoice) float64 {
	f := 90 + 60*math.Exp(-v.t*18)
	v.phase += f / k.sr
	v.phase -= math.Floor(v.phase)
	return math.Sin(2*math.Pi*v.phase) * math.Exp(-v.t/0.2)
}

func (k *DrumKit) cymbal(v *drumVoice, decay float64) float64 {
	n := v.noise.Next()
	hp := n - v.hpLast + 0.35*v.hp
	v.hpLast = n
	v.hp = hp
	return hp * math.Exp(-v.t/decay) * 0.22
}

// Render adds the kit into buf.
func (k *DrumKit) Render(buf []float32, frames int) {
	gain := k.params["gain"] * 0.9
	for _, v := range k.voices {
		if !v.active {
			continue
		}
		for i := 0; i < frames; i++ {
			var s float64
			switch v.kind {
			case 36, 35:
				s = k.kick(v)
			case 38, 40:
				s = k.snare(v)
			case 39:
				s = k.clap(v)
			case 42:
				s = k.hat(v, false)
			case 46:
				s = k.hat(v, true)
			case 45:
				s = k.tom(v)
			case 49:
				s = k.cymbal(v, 0.6)
			case 51:
				s = k.cymbal(v, 0.35)
			case 37:
				s = k.rim(v)
			default:
				s = k.tom(v) * 0.5
			}
			v.t += 1 / k.sr
			v.env = math.Exp(-v.t / v.decay)
			if v.t > v.decay*4+0.2 {
				v.active = false
				break
			}
			out := float32(s * gain)
			buf[i*2] += out
			buf[i*2+1] += out
		}
	}
}

func (k *DrumKit) rim(v *drumVoice) float64 {
	v.phase += 800 / k.sr
	v.phase -= math.Floor(v.phase)
	tone := math.Sin(2*math.Pi*v.phase) * math.Exp(-v.t*160)
	n := v.noise.Next() * math.Exp(-v.t*200)
	return tone*0.4 + n*0.3
}
