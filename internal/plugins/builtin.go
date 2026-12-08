package plugins

import (
	"math"

	"github.com/neko233-com/wisp/internal/dsp"
)

// builtinFX registers Wisp's own effects. They are ordinary Processors so the
// mixer treats them exactly like a plugin from ./plugins.
func builtinFX() []Descriptor {
	return []Descriptor{
		{Info: Info{ID: "wisp.eq", Name: "Channel EQ", Vendor: "Wisp", Version: "1.0", Kind: KindFX, Realtime: true,
			Description: "Four band tone shaping with low and high shelves.",
			Params: []ParamSpec{
				{ID: "lowGain", Name: "Low", Min: -18, Max: 18, Default: 0, Unit: "dB"},
				{ID: "lowFreq", Name: "Low Freq", Min: 30, Max: 400, Default: 120, Unit: "Hz"},
				{ID: "midGain", Name: "Mid", Min: -18, Max: 18, Default: 0, Unit: "dB"},
				{ID: "midFreq", Name: "Mid Freq", Min: 200, Max: 6000, Default: 1200, Unit: "Hz"},
				{ID: "midQ", Name: "Mid Q", Min: 0.2, Max: 6, Default: 0.9},
				{ID: "highGain", Name: "High", Min: -18, Max: 18, Default: 0, Unit: "dB"},
				{ID: "highFreq", Name: "High Freq", Min: 2000, Max: 16000, Default: 8000, Unit: "Hz"},
			}},
			Source: "builtin", New: func() (Processor, error) { return newEQ(), nil }},
		{Info: Info{ID: "wisp.comp", Name: "Bus Compressor", Vendor: "Wisp", Version: "1.0", Kind: KindFX, Realtime: true,
			Description: "Stereo-linked compressor with soft knee.",
			Params: []ParamSpec{
				{ID: "threshold", Name: "Threshold", Min: -48, Max: 0, Default: -18, Unit: "dB"},
				{ID: "ratio", Name: "Ratio", Min: 1, Max: 20, Default: 3},
				{ID: "attack", Name: "Attack", Min: 0.0005, Max: 0.2, Default: 0.01, Unit: "s"},
				{ID: "release", Name: "Release", Min: 0.02, Max: 2, Default: 0.12, Unit: "s"},
				{ID: "makeup", Name: "Makeup", Min: 0, Max: 18, Default: 0, Unit: "dB"},
			}},
			Source: "builtin", New: func() (Processor, error) { return newComp(), nil }},
		{Info: Info{ID: "wisp.tape", Name: "Tape Drive", Vendor: "Wisp", Version: "1.0", Kind: KindFX, Realtime: true,
			Description: "Saturation, tone loss and wow for tape-flavoured buses.",
			Params: []ParamSpec{
				{ID: "drive", Name: "Drive", Min: 0, Max: 1, Default: 0.35},
				{ID: "tone", Name: "Tone", Min: 800, Max: 18000, Default: 9000, Unit: "Hz"},
				{ID: "wow", Name: "Wow", Min: 0, Max: 1, Default: 0.15},
				{ID: "mix", Name: "Mix", Min: 0, Max: 1, Default: 0.8},
			}},
			Source: "builtin", New: func() (Processor, error) { return newTape(), nil }},
		{Info: Info{ID: "wisp.reverb", Name: "Space Reverb", Vendor: "Wisp", Version: "1.0", Kind: KindFX, Realtime: true,
			Description: "Eight-comb stereo reverb with damping and pre-delay.",
			Params: []ParamSpec{
				{ID: "mix", Name: "Mix", Min: 0, Max: 1, Default: 0.3},
				{ID: "damp", Name: "Damp", Min: 0, Max: 0.95, Default: 0.35},
				{ID: "predelay", Name: "Pre Delay", Min: 0, Max: 0.2, Default: 0.02, Unit: "s"},
			}},
			Source: "builtin", New: func() (Processor, error) { return newReverbFX(), nil }},
		{Info: Info{ID: "wisp.delay", Name: "Ping Pong", Vendor: "Wisp", Version: "1.0", Kind: KindFX, Realtime: true,
			Description: "Stereo ping-pong delay with damping in the feedback loop.",
			Params: []ParamSpec{
				{ID: "time", Name: "Time", Min: 0.01, Max: 1.5, Default: 0.28, Unit: "s"},
				{ID: "feedback", Name: "Feedback", Min: 0, Max: 0.95, Default: 0.42},
				{ID: "tone", Name: "Tone", Min: 500, Max: 16000, Default: 6000, Unit: "Hz"},
				{ID: "mix", Name: "Mix", Min: 0, Max: 1, Default: 0.25},
			}},
			Source: "builtin", New: func() (Processor, error) { return newDelayFX(), nil }},
		{Info: Info{ID: "wisp.limiter", Name: "Master Limiter", Vendor: "Wisp", Version: "1.0", Kind: KindFX, Realtime: true,
			Description: "Last stage peak limiter for the master bus.",
			Params: []ParamSpec{
				{ID: "ceiling", Name: "Ceiling", Min: -6, Max: 0, Default: -0.3, Unit: "dB"},
				{ID: "release", Name: "Release", Min: 0.01, Max: 1, Default: 0.1, Unit: "s"},
			}},
			Source: "builtin", New: func() (Processor, error) { return newLimiterFX(), nil }},
		{Info: Info{ID: "wisp.analog", Name: "Analog Drift", Vendor: "Wisp", Version: "1.0", Kind: KindFX, Realtime: true,
			Description: "Slow detune and chorus for width on pads and keys.",
			Params: []ParamSpec{
				{ID: "rate", Name: "Rate", Min: 0.05, Max: 3, Default: 0.35, Unit: "Hz"},
				{ID: "depth", Name: "Depth", Min: 0.0005, Max: 0.009, Default: 0.003},
				{ID: "mix", Name: "Mix", Min: 0, Max: 1, Default: 0.3},
			}},
			Source: "builtin", New: func() (Processor, error) { return newChorusFX(), nil }},
	}
}

type eqFX struct {
	sr                   float64
	loL, loR, mdL, mdR   dsp.Biquad
	hiL, hiR             dsp.Biquad
	params               map[string]float64
	dirty                bool
}

func newEQ() *eqFX {
	return &eqFX{params: map[string]float64{
		"lowGain": 0, "lowFreq": 120, "midGain": 0, "midFreq": 1200,
		"midQ": 0.9, "highGain": 0, "highFreq": 8000,
	}, dirty: true}
}

func (e *eqFX) Prepare(sr int) { e.sr = float64(sr); e.dirty = true }
func (e *eqFX) Reset() {
	e.loL.Reset()
	e.loR.Reset()
	e.mdL.Reset()
	e.mdR.Reset()
	e.hiL.Reset()
	e.hiR.Reset()
}
func (e *eqFX) Close() error                 { return nil }
func (e *eqFX) Param(id string) float64      { return e.params[id] }
func (e *eqFX) SetParam(id string, v float64) { e.params[id] = v; e.dirty = true }

func (e *eqFX) update() {
	if !e.dirty {
		return
	}
	if e.sr == 0 {
		e.sr = 48000
	}
	e.loL.SetLowShelf(e.sr, e.params["lowFreq"], e.params["lowGain"])
	e.loR = e.loL
	e.mdL.SetPeak(e.sr, e.params["midFreq"], e.params["midQ"], e.params["midGain"])
	e.mdR = e.mdL
	e.hiL.SetHighShelf(e.sr, e.params["highFreq"], e.params["highGain"])
	e.hiR = e.hiL
	e.dirty = false
}

func (e *eqFX) Process(buf []float32, frames int, ctx Context) {
	e.update()
	for i := 0; i < frames; i++ {
		l := float64(buf[i*2])
		r := float64(buf[i*2+1])
		l = e.hiL.Process(e.mdL.Process(e.loL.Process(l)))
		r = e.hiR.Process(e.mdR.Process(e.loR.Process(r)))
		buf[i*2] = float32(l)
		buf[i*2+1] = float32(r)
	}
}

type compFX struct {
	c      *dsp.Compressor
	params map[string]float64
}

func newComp() *compFX {
	return &compFX{params: map[string]float64{
		"threshold": -18, "ratio": 3, "attack": 0.01, "release": 0.12, "makeup": 0,
	}}
}

func (c *compFX) Prepare(sr int) {
	c.c = dsp.NewCompressor(float64(sr))
	if c.params != nil {
		c.apply()
	}
}
func (c *compFX) apply() {
	c.c.ThresholdDB = c.params["threshold"]
	c.c.Ratio = math.Max(1, c.params["ratio"])
	c.c.Attack = c.params["attack"]
	c.c.Release = c.params["release"]
	c.c.MakeupDB = c.params["makeup"]
}
func (c *compFX) Process(buf []float32, frames int, ctx Context) {
	if c.c == nil {
		c.Prepare(int(ctx.SampleRate))
	}
	c.apply()
	for i := 0; i < frames; i++ {
		l, r, _ := c.c.Process(float64(buf[i*2]), float64(buf[i*2+1]))
		buf[i*2] = float32(l)
		buf[i*2+1] = float32(r)
	}
}
func (c *compFX) SetParam(id string, v float64) { c.params[id] = v }
func (c *compFX) Param(id string) float64      { return c.params[id] }
func (c *compFX) Reset() {
	if c.c != nil {
		c.c.Reset()
	}
}
func (c *compFX) Close() error { return nil }

type tapeFX struct {
	sr       float64
	sat      *dsp.Saturation
	tone     [2]dsp.Biquad
	line     *dsp.DelayLine
	ph       float64
	params   map[string]float64
}

func newTape() *tapeFX {
	return &tapeFX{sat: dsp.NewSaturation(), params: map[string]float64{
		"drive": 0.35, "tone": 9000, "wow": 0.15, "mix": 0.8,
	}}
}

func (t *tapeFX) Prepare(sr int) {
	t.sr = float64(sr)
	t.line = dsp.NewDelayLine(t.sr, 0.05)
	t.tone[0].SetLowpass(t.sr, t.params["tone"], 0.7)
	t.tone[1] = t.tone[0]
}
func (t *tapeFX) SetParam(id string, v float64) {
	t.params[id] = v
	if id == "tone" && t.sr > 0 {
		t.tone[0].SetLowpass(t.sr, v, 0.7)
		t.tone[1] = t.tone[0]
	}
}
func (t *tapeFX) Param(id string) float64 { return t.params[id] }
func (t *tapeFX) Reset() {
	if t.line != nil {
		t.line.Reset()
	}
}
func (t *tapeFX) Close() error { return nil }

func (t *tapeFX) Process(buf []float32, frames int, ctx Context) {
	if t.line == nil {
		t.Prepare(int(ctx.SampleRate))
	}
	t.sat.Drive = t.params["drive"]
	t.sat.Mix = 1
	wow := t.params["wow"]
	mix := t.params["mix"]
	lp := t.tone[0]
	rp := t.tone[1]
	for i := 0; i < frames; i++ {
		l := float64(buf[i*2])
		r := float64(buf[i*2+1])
		wetL, wetR := t.sat.Process(l, r)
		if wow > 0 {
			mod := math.Sin(t.ph*2*math.Pi) * wow * 0.002 * t.sr
			wetL, wetR = t.line.Read(0.01*t.sr+mod*wow)
			t.line.Write(wetL, wetR)
			t.ph += 0.31 / t.sr
			if t.ph >= 1 {
				t.ph--
			}
		}
		wetL = lp.Process(wetL)
		wetR = rp.Process(wetR)
		buf[i*2] = float32(l*(1-mix) + wetL*mix)
		buf[i*2+1] = float32(r*(1-mix) + wetR*mix)
	}
}

type reverbFX struct {
	r      *dsp.Reverb
	params map[string]float64
	sr     float64
}

func newReverbFX() *reverbFX {
	return &reverbFX{params: map[string]float64{"mix": 0.3, "damp": 0.35, "predelay": 0.02}}
}
func (v *reverbFX) Prepare(sr int) {
	v.sr = float64(sr)
	v.r = dsp.NewReverb(v.sr)
	v.r.SetMix(1)
}
func (v *reverbFX) Process(buf []float32, frames int, ctx Context) {
	if v.r == nil {
		v.Prepare(int(ctx.SampleRate))
	}
	v.r.SetDamp(v.params["damp"])
	v.r.SetPreDelay(v.params["predelay"], v.sr)
	mix := v.params["mix"]
	for i := 0; i < frames; i++ {
		l := float64(buf[i*2])
		r := float64(buf[i*2+1])
		wl, wr := v.r.Process(l, r)
		buf[i*2] = float32(l*(1-mix) + wl*mix)
		buf[i*2+1] = float32(r*(1-mix) + wr*mix)
	}
}
func (v *reverbFX) SetParam(id string, val float64) { v.params[id] = val }
func (v *reverbFX) Param(id string) float64        { return v.params[id] }
func (v *reverbFX) Reset() {
	if v.r != nil {
		v.r.Reset()
	}
}
func (v *reverbFX) Close() error { return nil }

type delayFX struct {
	sr       float64
	line     *dsp.DelayLine
	lp, rp   dsp.Biquad
	params   map[string]float64
}

func newDelayFX() *delayFX {
	return &delayFX{params: map[string]float64{"time": 0.28, "feedback": 0.42, "tone": 6000, "mix": 0.25}}
}
func (d *delayFX) Prepare(sr int) {
	d.sr = float64(sr)
	d.line = dsp.NewDelayLine(d.sr, 2)
	d.lp.SetLowpass(d.sr, d.params["tone"], 0.7)
	d.rp = d.lp
}
func (d *delayFX) SetParam(id string, v float64) {
	d.params[id] = v
	if id == "tone" && d.sr > 0 {
		d.lp.SetLowpass(d.sr, v, 0.7)
		d.rp = d.lp
	}
}
func (d *delayFX) Param(id string) float64 { return d.params[id] }
func (d *delayFX) Reset() {
	if d.line != nil {
		d.line.Reset()
	}
}
func (d *delayFX) Close() error { return nil }

func (d *delayFX) Process(buf []float32, frames int, ctx Context) {
	if d.line == nil {
		d.Prepare(int(ctx.SampleRate))
	}
	delaySamples := math.Max(1, d.params["time"]*d.sr)
	fb := d.params["feedback"]
	mix := d.params["mix"]
	for i := 0; i < frames; i++ {
		inL := float64(buf[i*2])
		inR := float64(buf[i*2+1])
		dl, dr := d.line.Read(delaySamples)
		dl = d.lp.Process(dl)
		dr = d.rp.Process(dr)
		d.line.Write(inL+dr*fb, inR+dl*fb)
		buf[i*2] = float32(inL*(1-mix) + dl*mix)
		buf[i*2+1] = float32(inR*(1-mix) + dr*mix)
	}
}

type limiterFX struct {
	l      *dsp.Limiter
	params map[string]float64
	sr     float64
}

func newLimiterFX() *limiterFX {
	return &limiterFX{params: map[string]float64{"ceiling": -0.3, "release": 0.1}}
}
func (l *limiterFX) Prepare(sr int) {
	l.sr = float64(sr)
	l.l = dsp.NewLimiter(l.sr)
}
func (l *limiterFX) Process(buf []float32, frames int, ctx Context) {
	if l.l == nil {
		l.Prepare(int(ctx.SampleRate))
	}
	l.l.Ceiling = dsp.DBToGain(l.params["ceiling"])
	for i := 0; i < frames; i++ {
		a, b := l.l.Process(float64(buf[i*2]), float64(buf[i*2+1]))
		buf[i*2] = float32(a)
		buf[i*2+1] = float32(b)
	}
}
func (l *limiterFX) SetParam(id string, v float64) { l.params[id] = v }
func (l *limiterFX) Param(id string) float64      { return l.params[id] }
func (l *limiterFX) Reset() {
	if l.l != nil {
		*l.l = *dsp.NewLimiter(l.sr)
	}
}
func (l *limiterFX) Close() error { return nil }

type chorusFX struct {
	ch     *dsp.Chorus
	params map[string]float64
}

func newChorusFX() *chorusFX {
	return &chorusFX{params: map[string]float64{"rate": 0.35, "depth": 0.003, "mix": 0.3}}
}
func (c *chorusFX) Prepare(sr int) { c.ch = dsp.NewChorus(float64(sr)) }
func (c *chorusFX) Process(buf []float32, frames int, ctx Context) {
	if c.ch == nil {
		c.Prepare(int(ctx.SampleRate))
	}
	c.ch.Set(c.params["rate"], c.params["depth"], c.params["mix"])
	for i := 0; i < frames; i++ {
		l, r := c.ch.Process(float64(buf[i*2]), float64(buf[i*2+1]))
		buf[i*2] = float32(l)
		buf[i*2+1] = float32(r)
	}
}
func (c *chorusFX) SetParam(id string, v float64) { c.params[id] = v }
func (c *chorusFX) Param(id string) float64      { return c.params[id] }
func (c *chorusFX) Reset() {
	if c.ch != nil {
		*c.ch = *dsp.NewChorus(48000)
	}
}
func (c *chorusFX) Close() error { return nil }
