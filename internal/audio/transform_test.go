package audio

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
)

// toneProject builds a one-track project holding a sine at path.
func toneProject(t *testing.T, sr int, hz, seconds float64) (*model.Project, *model.AudioRef) {
	t.Helper()
	n := int(float64(sr) * seconds)
	buf := make([]float32, n*2)
	for i := 0; i < n; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*hz*float64(i)/float64(sr)))
		buf[i*2], buf[i*2+1] = v, v
	}
	path := filepath.Join(t.TempDir(), "tone.wav")
	if err := WriteWAV(path, buf, sr); err != nil {
		t.Fatalf("write tone: %v", err)
	}
	ref := &model.AudioRef{Path: path, Name: "tone.wav", SampleRate: sr, Channels: 2, Frames: int64(n)}
	p := model.NewProject("tone")
	p.SampleRate = sr
	p.BPM = 120
	p.MasterGain = 1
	p.Tracks = []*model.Track{{ID: "trk-1", Name: "Audio", Kind: model.TrackAudio,
		Color: "#6ea8fe", Volume: 1, Automation: map[string]*model.Envelope{}}}
	return p, ref
}

func addToneClip(p *model.Project, ref *model.AudioRef, length, stretch, pitch float64) {
	p.Tracks[0].Clips = []*model.Clip{{ID: "clp-1", Name: "tone", Kind: model.ClipAudio,
		Start: 0, Length: length, Gain: 1, Stretch: stretch, Pitch: pitch, Audio: ref}}
}

// energyBetween sums squared samples in a time window.
func energyBetween(data []float32, fromSec, toSec float64) float64 {
	sr := 48000
	from := int(fromSec * float64(sr))
	to := int(toSec * float64(sr))
	frames := len(data) / 2
	if from < 0 {
		from = 0
	}
	if to > frames {
		to = frames
	}
	var e float64
	for i := from; i < to; i++ {
		e += float64(data[i*2]) * float64(data[i*2])
	}
	return e
}

func dominantFreq(data []float32, freqs ...float64) float64 {
	sr := 48000
	best, bestE := freqs[0], -1.0
	for _, f := range freqs {
		var re, im float64
		for i := 0; i < len(data)/2; i++ {
			ph := 2 * math.Pi * f * float64(i) / float64(sr)
			v := float64(data[i*2])
			re += v * math.Cos(ph)
			im -= v * math.Sin(ph)
		}
		if e := re*re + im*im; e > bestE {
			best, bestE = f, e
		}
	}
	return best
}

func render(t *testing.T, p *model.Project, beats float64) []float32 {
	t.Helper()
	reg := plugins.NewRegistry()
	out := filepath.Join(t.TempDir(), "out.wav")
	if _, err := RenderOffline(p, reg, 0, beats, out); err != nil {
		t.Fatalf("render: %v", err)
	}
	src, err := ReadWAV(out)
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	return src.Data
}

// TestStretchedClipPlaysTwiceAsLongAtTheSamePitch is the contract of the
// stretcher at the engine level: twice the timeline, same note.
func TestStretchedClipPlaysTwiceAsLongAtTheSamePitch(t *testing.T) {
	const sr = 48000
	plain, ref := toneProject(t, sr, 440, 1)
	addToneClip(plain, ref, 2, 1, 0) // one second at 120 BPM

	stretched, ref2 := toneProject(t, sr, 440, 1)
	addToneClip(stretched, ref2, 4, 2, 0)

	a := render(t, plain, 4)      // 2 s of timeline
	b := render(t, stretched, 4)  // 2 s of timeline

	// The plain clip stops at beat 2 (1 s). The stretched one still has signal.
	plainTail := energyBetween(a, 1.2, 1.9)
	stretchTail := energyBetween(b, 1.2, 1.9)
	if plainTail > 1e-4 {
		t.Errorf("plain clip leaked past its end: %.6f", plainTail)
	}
	if stretchTail < 0.5 {
		t.Errorf("stretched clip is silent in its second half: %.6f", stretchTail)
	}
	if got := dominantFreq(b, 220, 440, 880); got != 440 {
		t.Errorf("stretched clip pitched to %.0f Hz, want 440", got)
	}
}

func TestPitchShiftedClipIsAnOctaveUp(t *testing.T) {
	const sr = 48000
	p, ref := toneProject(t, sr, 440, 1)
	addToneClip(p, ref, 2, 1, 12)
	data := render(t, p, 2)
	if got := dominantFreq(data, 440, 880); got != 880 {
		t.Fatalf("pitched clip reads %.0f Hz, want 880", got)
	}
	// Length is untouched: the clip still ends at beat 2.
	if e := energyBetween(data, 1.05, 1.5); e > 1e-4 {
		t.Errorf("pitch shift changed the clip length: tail energy %.6f", e)
	}
}

// TestMetronomeIsMonitorOnly pins both halves: the click exists in playback and
// never in a render.
func TestMetronomeIsMonitorOnly(t *testing.T) {
	const sr = 48000
	p := model.NewProject("click")
	p.SampleRate = sr
	p.BPM = 120
	p.MasterGain = 1
	p.Metronome = model.Metronome{Enabled: true, Level: 0.6}

	reg := plugins.NewRegistry()
	e := NewEngine(sr, reg)
	e.Sync(p)
	g := e.g.Load()
	if g == nil {
		t.Fatal("no graph")
	}
	out := make([]float32, 48000*2)
	g.render(0, 48000, out)
	var peak float64
	for _, v := range out {
		if a := math.Abs(float64(v)); a > peak {
			peak = a
		}
	}
	if peak < 0.05 {
		t.Fatalf("no click in playback, peak=%.4f", peak)
	}
	// One beat at 120 BPM is 0.5 s: the click is at 0 and at 0.5 s, not between.
	if e := energyBetween(out, 0.1, 0.4); e > 1e-3 {
		t.Errorf("click energy between beats: %.6f", e)
	}
	if e := energyBetween(out, 0.5, 0.6); e < 1e-3 {
		t.Errorf("no click on the second beat: %.6f", e)
	}

	rendered := render(t, p, 2)
	if e := energyBetween(rendered, 0, 1); e > 1e-6 {
		t.Errorf("metronome leaked into the render: %.6f", e)
	}
}

func TestLiveNoteReachesTheInstrument(t *testing.T) {
	const sr = 48000
	p := model.NewProject("live")
	p.SampleRate = sr
	p.BPM = 120
	p.MasterGain = 1
	p.Tracks = []*model.Track{{ID: "trk-1", Name: "Keys", Kind: model.TrackMIDI,
		Color: "#6ea8fe", Volume: 1, Automation: map[string]*model.Envelope{},
		Instrument: model.Instrument{Plugin: "wisp.synth", Params: map[string]float64{}}}}

	e := NewEngine(sr, plugins.NewRegistry())
	e.Sync(p)
	e.LiveNote("trk-1", 60, 0.9, false)
	out := make([]float32, 4096*2)
	e.renderBlock(out, 4096)
	var peak float64
	for _, v := range out {
		if a := math.Abs(float64(v)); a > peak {
			peak = a
		}
	}
	if peak < 0.01 {
		t.Fatalf("live note was not audible, peak=%.4f", peak)
	}
}
