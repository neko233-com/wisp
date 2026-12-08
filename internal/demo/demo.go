// Package demo builds the projects Wisp ships with. Every note is generated,
// so the demos load instantly without audio files and double as arrangement and
// mix references.
package demo

import (
	"fmt"

	"github.com/neko233-com/wisp/internal/model"
)

// Demo is one built-in project.
type Demo struct {
	ID          string
	Name        string
	Description string
	BPM         float64
	Bars        int
	Build       func() *model.Project
}

// All lists the demos in menu order.
func All() []Demo {
	return []Demo{
		{ID: "neon-drive", Name: "Neon Drive", BPM: 124, Bars: 16,
			Description: "Synthwave: gated drums, octave bass, wide pad, 16th arp.", Build: neonDrive},
		{ID: "berlin-deep", Name: "Berlin Deep", BPM: 128, Bars: 16,
			Description: "Techno: four-on-the-floor, acid line with cutoff automation, dub stabs.", Build: berlinDeep},
		{ID: "cinematic-drift", Name: "Cinematic Drift", BPM: 76, Bars: 8,
			Description: "Ambient: slow pad swell, bell motif, drone and long reverb.", Build: cinematicDrift},
	}
}

// ByID builds one demo by id.
func ByID(id string) (*model.Project, bool) {
	for _, d := range All() {
		if d.ID == id {
			return d.Build(), true
		}
	}
	return nil, false
}

func fx(id string, params map[string]float64) model.FXSlot {
	return model.FXSlot{ID: model.NewID("fx"), Plugin: id, Mix: 1, Params: params}
}

func track(name string, kind model.TrackKind, color, inst string, params map[string]float64, chain ...model.FXSlot) *model.Track {
	t := &model.Track{
		ID: model.NewID("trk"), Name: name, Kind: kind, Color: color,
		Volume: 0.8, Height: 84, FX: chain,
		Automation: map[string]*model.Envelope{},
	}
	if inst != "" {
		t.Instrument = model.Instrument{Plugin: inst, Params: params}
	}
	return t
}

func clip(name string, start, length float64, notes []model.Note) *model.Clip {
	c := &model.Clip{
		ID: model.NewID("clp"), Name: name, Kind: model.ClipMIDI,
		Start: start, Length: length, Gain: 1, Notes: notes,
	}
	c.SortNotes()
	return c
}

// note appends one note.
func note(start, length float64, key int, vel float64) model.Note {
	return model.Note{Start: start, Length: length, Key: key, Vel: vel}
}

// repeat lays a motif at each offset.
func repeat(dst []model.Note, motif []model.Note, every float64, times int) []model.Note {
	for i := 0; i < times; i++ {
		for _, n := range motif {
			n.Start += float64(i) * every
			dst = append(dst, n)
		}
	}
	return dst
}

func neonDrive() *model.Project {
	p := model.NewProject("Neon Drive")
	p.Author = "Wisp"
	p.BPM = 124
	p.Loop = model.Loop{Enabled: false, Start: 0, End: 64}
	p.Notes = "Try the arp track's delay, or drag the pad volume automation."

	drums := track("Gated Drums", model.TrackMIDI, "#ff5f7e", "wisp.drums",
		map[string]float64{"gain": 0.95, "tune": 0, "decay": 1.1, "snap": 0.45},
		fx("wisp.tape", map[string]float64{"drive": 0.22, "tone": 12000, "wow": 0.1, "mix": 0.5}),
		fx("wisp.eq", map[string]float64{"lowGain": 2, "lowFreq": 90, "midGain": -2, "midFreq": 900, "highGain": 1.5, "highFreq": 7000}),
	)
	var d []model.Note
	for bar := 0.0; bar < 64; bar += 4 {
		for _, k := range []int{36} {
			d = append(d, note(bar, 0.25, k, 1))
			d = append(d, note(bar+2, 0.25, k, 0.9))
		}
		d = append(d, note(bar+1, 0.25, 38, 0.85), note(bar+3, 0.25, 38, 0.95))
		for beat := 0.0; beat < 4; beat += 0.5 {
			v := 0.5
			if beat == 0 {
				v = 0.7
			}
			d = append(d, note(bar+beat, 0.2, 42, v))
		}
		if int(bar/4)%4 == 3 {
			d = append(d, note(bar+3.5, 0.25, 46, 0.6))
		}
		if int(bar/4) == 4 {
			d = append(d, note(bar, 1.5, 49, 0.7))
		}
	}
	drums.Clips = []*model.Clip{clip("Drums 16 bars", 0, 64, d)}

	bass := track("Octave Bass", model.TrackMIDI, "#ffb347", "wisp.synth",
		map[string]float64{"wave": 0, "detune": 0.06, "mix": 0.2, "sub": 0.65, "cutoff": 420, "reso": 1.6, "envamt": 0.5, "attack": 0.004, "decay": 0.18, "sustain": 0.2, "release": 0.12, "gain": 0.85, "octave": -2},
		fx("wisp.comp", map[string]float64{"threshold": -22, "ratio": 4, "attack": 0.006, "release": 0.09, "makeup": 2}),
	)
	var b []model.Note
	roots := []struct {
		key  int
		beat float64
	}{{45, 0}, {41, 16}, {48, 32}, {43, 48}}
	for _, r := range roots {
		for i := 0.0; i < 16; i += 0.5 {
			k := r.key
			if int(i*2)%2 == 1 {
				k += 12
			}
			b = append(b, note(r.beat+i, 0.42, k, 0.9))
		}
	}
	bass.Clips = []*model.Clip{clip("Bass 16 bars", 0, 64, b)}
	bass.Automation["volume"] = &model.Envelope{Param: "volume", Points: []model.Point{
		{Beat: 0, Value: 0.55}, {Beat: 16, Value: 0.85}, {Beat: 56, Value: 0.9}, {Beat: 64, Value: 0.6},
	}}

	pad := track("Wide Pad", model.TrackMIDI, "#8f7bff", "wisp.synth",
		map[string]float64{"wave": 0, "detune": 0.55, "mix": 0.65, "sub": 0.1, "cutoff": 2100, "reso": 0.5, "envamt": 0.2, "attack": 0.5, "decay": 0.8, "sustain": 0.75, "release": 1.4, "gain": 0.42, "octave": -1},
		fx("wisp.analog", map[string]float64{"rate": 0.22, "depth": 0.004, "mix": 0.4}),
		fx("wisp.reverb", map[string]float64{"mix": 0.32, "damp": 0.4, "predelay": 0.03}),
	)
	chords := [][3]int{{57, 60, 64}, {53, 57, 60}, {60, 64, 67}, {55, 59, 62}}
	var padNotes []model.Note
	for bar := 0; bar < 16; bar++ {
		ch := chords[bar%4]
		start := float64(bar) * 4
		for _, k := range ch {
			padNotes = append(padNotes, note(start, 3.8, k, 0.62))
		}
	}
	pad.Clips = []*model.Clip{clip("Pad 16 bars", 0, 64, padNotes)}

	arp := track("Arp Delay", model.TrackMIDI, "#39d0a6", "wisp.synth",
		map[string]float64{"wave": 1, "detune": 0.08, "mix": 0.5, "sub": 0, "cutoff": 3600, "reso": 1.1, "envamt": 0.35, "attack": 0.002, "decay": 0.12, "sustain": 0.05, "release": 0.15, "gain": 0.34, "octave": 1},
		fx("wisp.delay", map[string]float64{"time": 0.29, "feedback": 0.45, "tone": 5200, "mix": 0.3}),
	)
	var arpNotes []model.Note
	for bar := 0; bar < 16; bar++ {
		ch := chords[bar%4]
		for i := 0; i < 16; i++ {
			k := ch[i%3] + 12
			start := float64(bar)*4 + float64(i)*0.25
			arpNotes = append(arpNotes, note(start, 0.2, k, 0.55))
		}
	}
	arp.Clips = []*model.Clip{clip("Arp 16 bars", 0, 64, arpNotes)}

	p.Tracks = []*model.Track{drums, bass, pad, arp}
	p.MasterGain = 0.8
	p.MasterFX = []model.FXSlot{
		fx("wisp.comp", map[string]float64{"threshold": -14, "ratio": 2.2, "attack": 0.02, "release": 0.2, "makeup": 3}),
		fx("wisp.limiter", map[string]float64{"ceiling": -0.4, "release": 0.12}),
	}
	return p
}

func berlinDeep() *model.Project {
	p := model.NewProject("Berlin Deep")
	p.Author = "Wisp"
	p.BPM = 128
	p.Loop = model.Loop{Enabled: false, Start: 0, End: 64}
	p.Notes = "The acid track has a cutoff automation lane. Open the FX rack and turn up its delay."

	drums := track("Warehouse Kit", model.TrackMIDI, "#ff7a45", "wisp.drums",
		map[string]float64{"gain": 1.05, "tune": -2, "decay": 1.3, "snap": 0.55},
		fx("wisp.comp", map[string]float64{"threshold": -20, "ratio": 5, "attack": 0.003, "release": 0.08, "makeup": 4}),
	)
	var d []model.Note
	for bar := 0.0; bar < 64; bar += 4 {
		for i := 0.0; i < 4; i++ {
			d = append(d, note(bar+i, 0.25, 36, 1))
		}
		d = append(d, note(bar+1, 0.25, 39, 0.5), note(bar+3, 0.25, 39, 0.55))
		for i := 0.0; i < 4; i++ {
			d = append(d, note(bar+i+0.5, 0.2, 46, 0.42))
		}
		for i := 0.0; i < 8; i++ {
			d = append(d, note(bar+i*0.5+0.25, 0.12, 42, 0.35))
		}
		if int(bar/4)%8 == 7 {
			d = append(d, note(bar+3.5, 0.25, 38, 0.8))
		}
	}
	drums.Clips = []*model.Clip{clip("Beat 16 bars", 0, 64, d)}

	bass := track("Acid Line", model.TrackMIDI, "#f7d154", "wisp.synth",
		map[string]float64{"wave": 0, "detune": 0.02, "mix": 0.1, "sub": 0.4, "cutoff": 300, "reso": 4.2, "envamt": 0.85, "attack": 0.002, "decay": 0.14, "sustain": 0.1, "release": 0.08, "gain": 0.8, "octave": -2},
		fx("wisp.tape", map[string]float64{"drive": 0.4, "tone": 8000, "wow": 0.05, "mix": 0.6}),
		fx("wisp.delay", map[string]float64{"time": 0.35, "feedback": 0.3, "tone": 4000, "mix": 0.15}),
	)
	pattern := []int{0, 0, 12, 0, 7, 0, 10, 12, 0, 3, 0, 12, 7, 0, 10, 0}
	var acid []model.Note
	for bar := 0; bar < 16; bar++ {
		for i, semi := range pattern {
			start := float64(bar)*4 + float64(i)*0.25
			vel := 0.7
			if i%4 == 0 {
				vel = 1
			}
			acid = append(acid, note(start, 0.2, 45+semi, vel))
		}
	}
	bass.Clips = []*model.Clip{clip("Acid 16 bars", 0, 64, acid)}
	bass.Automation["volume"] = &model.Envelope{Param: "volume", Points: []model.Point{
		{Beat: 0, Value: 0.5}, {Beat: 24, Value: 0.8}, {Beat: 64, Value: 0.85},
	}}

	stabTrack := track("Dub Stabs", model.TrackMIDI, "#5ad2ff", "wisp.synth",
		map[string]float64{"wave": 1, "detune": 0.3, "mix": 0.4, "sub": 0, "cutoff": 1500, "reso": 1.2, "envamt": 0.4, "attack": 0.002, "decay": 0.2, "sustain": 0, "release": 0.35, "gain": 0.38, "octave": -1},
		fx("wisp.delay", map[string]float64{"time": 0.42, "feedback": 0.55, "tone": 3000, "mix": 0.35}),
		fx("wisp.reverb", map[string]float64{"mix": 0.25, "damp": 0.55, "predelay": 0.05}),
	)
	var stabNotes []model.Note
	for bar := 0; bar < 16; bar++ {
		if bar%4 == 2 || bar%4 == 3 {
			for _, k := range []int{57, 60, 63} {
				stabNotes = append(stabNotes, note(float64(bar)*4+1.5, 0.3, k, 0.55))
			}
		}
	}
	stabTrack.Clips = []*model.Clip{clip("Stabs 16 bars", 0, 64, stabNotes)}

	p.Tracks = []*model.Track{drums, bass, stabTrack}
	p.MasterGain = 0.8
	p.MasterFX = []model.FXSlot{
		fx("wisp.comp", map[string]float64{"threshold": -12, "ratio": 2.5, "attack": 0.01, "release": 0.15, "makeup": 2.5}),
		fx("wisp.limiter", map[string]float64{"ceiling": -0.3, "release": 0.1}),
	}
	return p
}

func cinematicDrift() *model.Project {
	p := model.NewProject("Cinematic Drift")
	p.Author = "Wisp"
	p.BPM = 76
	p.Loop = model.Loop{Enabled: true, Start: 0, End: 32}
	p.Notes = "Slow attack pad, bell motif with long tail, drone underneath. Watch the master fade."

	pad := track("Glass Pad", model.TrackMIDI, "#9b8cff", "wisp.synth",
		map[string]float64{"wave": 3, "detune": 0.7, "mix": 0.75, "sub": 0.15, "cutoff": 1800, "reso": 0.4, "envamt": 0.15, "attack": 1.8, "decay": 1.2, "sustain": 0.8, "release": 3.5, "gain": 0.5, "octave": -1},
		fx("wisp.analog", map[string]float64{"rate": 0.12, "depth": 0.005, "mix": 0.45}),
		fx("wisp.reverb", map[string]float64{"mix": 0.55, "damp": 0.25, "predelay": 0.08}),
	)
	chords := [][4]int{{50, 57, 62, 66}, {48, 55, 60, 64}, {46, 53, 58, 62}, {45, 52, 57, 61}}
	var padNotes []model.Note
	for bar := 0; bar < 8; bar++ {
		ch := chords[bar%4]
		for _, k := range ch {
			padNotes = append(padNotes, note(float64(bar)*4, 7.5, k, 0.55))
		}
	}
	pad.Clips = []*model.Clip{clip("Pad 8 bars", 0, 32, padNotes)}

	bell := track("Bell Motif", model.TrackMIDI, "#7ee7ff", "wisp.synth",
		map[string]float64{"wave": 2, "detune": 0.05, "mix": 0.2, "sub": 0, "cutoff": 9000, "reso": 0.3, "envamt": 0.1, "attack": 0.004, "decay": 1.6, "sustain": 0, "release": 2.2, "gain": 0.35, "octave": 0},
		fx("wisp.reverb", map[string]float64{"mix": 0.6, "damp": 0.3, "predelay": 0.12}),
		fx("wisp.delay", map[string]float64{"time": 0.62, "feedback": 0.4, "tone": 7000, "mix": 0.25}),
	)
	var bellNotes []model.Note
	motif := []struct {
		beat float64
		key  int
	}{{0.5, 78}, {1.5, 74}, {3, 81}, {5, 76}, {6, 74}, {8.5, 71}, {10, 74}, {12, 78}, {14, 81}}
	for bar := 0; bar < 8; bar += 4 {
		for _, m := range motif {
			bellNotes = append(bellNotes, note(float64(bar)*4+m.beat, 1.2, m.key, 0.62))
		}
	}
	bell.Clips = []*model.Clip{clip("Bells 8 bars", 0, 32, bellNotes)}

	drone := track("Sub Drone", model.TrackMIDI, "#3ad1a3", "wisp.synth",
		map[string]float64{"wave": 2, "detune": 0.01, "mix": 0.1, "sub": 0.9, "cutoff": 220, "reso": 0.3, "envamt": 0.05, "attack": 2.5, "decay": 2, "sustain": 0.9, "release": 4, "gain": 0.55, "octave": -2},
		fx("wisp.comp", map[string]float64{"threshold": -24, "ratio": 3, "attack": 0.03, "release": 0.3, "makeup": 3}),
	)
	drone.Clips = []*model.Clip{clip("Drone 8 bars", 0, 32, []model.Note{
		note(0, 30, 38, 0.7), note(16, 14, 36, 0.6),
	})}

	p.Tracks = []*model.Track{pad, bell, drone}
	p.MasterGain = 0.85
	p.MasterFX = []model.FXSlot{
		fx("wisp.reverb", map[string]float64{"mix": 0.18, "damp": 0.3, "predelay": 0.05}),
		fx("wisp.limiter", map[string]float64{"ceiling": -0.5, "release": 0.2}),
	}
	// A slow swell across the whole piece, then a fade at the very end.
	p.Tracks[0].Automation["volume"] = &model.Envelope{Param: "volume", Points: []model.Point{
		{Beat: 0, Value: 0.3, Curve: 0.4}, {Beat: 16, Value: 0.75}, {Beat: 30, Value: 0.85}, {Beat: 32, Value: 0.4},
	}}
	return p
}

// LengthSeconds reports a demo's approximate duration.
func (d Demo) LengthSeconds() float64 {
	return float64(d.Bars*4) * 60 / d.BPM
}

// Summary is a one line description used by the agent bridge.
func (d Demo) Summary() string {
	return fmt.Sprintf("%s · %.0f BPM · %d bars · %.0fs", d.Description, d.BPM, d.Bars, d.LengthSeconds())
}
