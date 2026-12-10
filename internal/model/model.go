// Package model holds Wisp's project data. It is plain data: no UI, no audio
// device, no plugin runtime. Everything here round-trips through JSON.
package model

import (
	"crypto/rand"
	"encoding/hex"
	"math"
	"sort"
	"strings"
	"time"
)

// TrackKind says what a track carries.
type TrackKind string

const (
	TrackAudio TrackKind = "audio"
	TrackMIDI  TrackKind = "midi"
	TrackBus   TrackKind = "bus"
)

// ClipKind says what is inside a clip.
type ClipKind string

const (
	ClipAudio ClipKind = "audio"
	ClipMIDI  ClipKind = "midi"
)

// Version is the current project format version.
const Version = 1

// Note is one MIDI note, positioned in beats relative to its clip.
type Note struct {
	Start  float64 `json:"start"`
	Length float64 `json:"length"`
	Key    int     `json:"key"`
	Vel    float64 `json:"vel"`
}

// End returns the note's end in clip beats.
func (n Note) End() float64 { return n.Start + n.Length }

// Point is one automation breakpoint, in beats.
type Point struct {
	Beat  float64 `json:"beat"`
	Value float64 `json:"value"`
	Curve float64 `json:"curve,omitempty"` // -1..1, 0 is linear
}

// Envelope is a parameter automation lane.
type Envelope struct {
	Param  string  `json:"param"`
	Points []Point `json:"points"`
}

// Value evaluates the envelope at beat, holding the ends. It is linear unless
// a point asks for a curve.
func (e *Envelope) Value(beat float64) (float64, bool) {
	if e == nil || len(e.Points) == 0 {
		return 0, false
	}
	p := e.Points
	if beat <= p[0].Beat {
		return p[0].Value, true
	}
	if beat >= p[len(p)-1].Beat {
		return p[len(p)-1].Value, true
	}
	i := sort.Search(len(p), func(i int) bool { return p[i].Beat >= beat })
	if i < len(p) && p[i].Beat == beat {
		return p[i].Value, true
	}
	a, b := p[i-1], p[i]
	span := b.Beat - a.Beat
	if span <= 0 {
		return b.Value, true
	}
	t := (beat - a.Beat) / span
	t = shape(t, a.Curve)
	return a.Value + (b.Value-a.Value)*t, true
}

func shape(t, curve float64) float64 {
	if curve == 0 {
		return t
	}
	if curve > 0 {
		return math.Pow(t, 1+curve*4)
	}
	return 1 - math.Pow(1-t, 1-curve*4)
}

// FXSlot is one plugin instance in a chain.
type FXSlot struct {
	ID     string             `json:"id"`
	Plugin string             `json:"plugin"`
	Bypass bool               `json:"bypass"`
	Mix    float64            `json:"mix"`
	Params map[string]float64 `json:"params,omitempty"`
}

// Instrument selects the generator of a MIDI track.
type Instrument struct {
	Plugin string             `json:"plugin"`
	Params map[string]float64 `json:"params,omitempty"`
}

// Send routes a track's signal to a bus track.
type Send struct {
	Target string  `json:"target"`
	Level  float64 `json:"level"`
	Pre    bool    `json:"pre,omitempty"`
}

// AudioRef points at an audio file on disk. Samples are decoded lazily and
// cached by the engine; peaks feed the waveform drawing.
type AudioRef struct {
	Path       string `json:"path"`
	Name       string `json:"name"`
	SampleRate int    `json:"sampleRate"`
	Channels   int    `json:"channels"`
	Frames     int64  `json:"frames"`
}

// Clip is a piece of timeline content: audio or MIDI.
type Clip struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Kind   ClipKind `json:"kind"`
	Start  float64  `json:"start"`  // beats
	Length float64  `json:"length"` // beats
	Offset float64  `json:"offset"` // beats into the source
	Gain   float64  `json:"gain"`
	FadeIn float64  `json:"fadeIn"`
	FadeOut float64 `json:"fadeOut"`
	Loop   bool     `json:"loop,omitempty"`
	Color  string   `json:"color,omitempty"`
	// Stretch is a duration multiplier for audio: 2 makes the source take twice
	// as long without moving its pitch. 0 and 1 both mean "as recorded".
	Stretch float64 `json:"stretch,omitempty"`
	// Pitch is a semitone offset that keeps the clip's length. +12 is an octave.
	Pitch  float64   `json:"pitch,omitempty"`
	Audio  *AudioRef `json:"audio,omitempty"`
	Notes  []Note    `json:"notes,omitempty"`
}

// End is the clip's end in project beats.
func (c *Clip) End() float64 { return c.Start + c.Length }

// SortNotes keeps notes ordered by start.
func (c *Clip) SortNotes() {
	sort.SliceStable(c.Notes, func(i, j int) bool {
		if c.Notes[i].Start == c.Notes[j].Start {
			return c.Notes[i].Key < c.Notes[j].Key
		}
		return c.Notes[i].Start < c.Notes[j].Start
	})
}

// Track is one lane: audio clips, an instrument's MIDI clips, or a bus.
type Track struct {
	ID         string              `json:"id"`
	Name       string              `json:"name"`
	Kind       TrackKind           `json:"kind"`
	Color      string              `json:"color"`
	Volume     float64             `json:"volume"`
	Pan        float64             `json:"pan"`
	Mute       bool                `json:"mute"`
	Solo       bool                `json:"solo"`
	Arm        bool                `json:"arm,omitempty"`
	Height     float64             `json:"height,omitempty"`
	ParentID   string              `json:"parent,omitempty"`
	Clips      []*Clip             `json:"clips,omitempty"`
	FX         []FXSlot            `json:"fx,omitempty"`
	Instrument Instrument          `json:"instrument,omitempty"`
	Sends      []Send              `json:"sends,omitempty"`
	Automation map[string]*Envelope `json:"automation,omitempty"`
}

// End returns the last clip end in beats.
func (t *Track) End() float64 {
	var end float64
	for _, c := range t.Clips {
		if e := c.End(); e > end {
			end = e
		}
	}
	return end
}

// Loop is the transport loop range, in beats.
type Loop struct {
	Enabled bool    `json:"enabled"`
	Start   float64 `json:"start"`
	End     float64 `json:"end"`
}

// Metronome is a monitoring preference that lives in the document so it
// survives a save. It is never part of a render.
type Metronome struct {
	Enabled bool    `json:"enabled"`
	Level   float64 `json:"level"`
}

// Project is the whole document.
type Project struct {
	Version    int       `json:"version"`
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Author     string    `json:"author,omitempty"`
	Notes      string    `json:"notes,omitempty"`
	BPM        float64   `json:"bpm"`
	TimeSigNum int       `json:"timeSigNum"`
	TimeSigDen int       `json:"timeSigDen"`
	SampleRate int       `json:"sampleRate"`
	MasterGain float64   `json:"masterGain"`
	MasterFX   []FXSlot  `json:"masterFx,omitempty"`
	Tracks     []*Track  `json:"tracks"`
	Loop       Loop      `json:"loop"`
	Metronome  Metronome `json:"metronome,omitempty"`
	Created    time.Time `json:"created"`
	Modified   time.Time `json:"modified"`
}

// Length is the last content end in beats, at least four bars.
func (p *Project) Length() float64 {
	var end float64
	for _, t := range p.Tracks {
		if e := t.End(); e > end {
			end = e
		}
	}
	min := float64(p.TimeSigNum) * 4
	if end < min {
		end = min
	}
	return math.Ceil(end)
}

// Track finds a track by id.
func (p *Project) Track(id string) *Track {
	for _, t := range p.Tracks {
		if t.ID == id {
			return t
		}
	}
	return nil
}

// TrackIndex finds a track's position.
func (p *Project) TrackIndex(id string) int {
	for i, t := range p.Tracks {
		if t.ID == id {
			return i
		}
	}
	return -1
}

// DefaultFXParams fills missing parameters from a plugin's defaults.
func (f *FXSlot) DefaultFXParams(defaults map[string]float64) {
	if f.Params == nil {
		f.Params = map[string]float64{}
	}
	for k, v := range defaults {
		if _, ok := f.Params[k]; !ok {
			f.Params[k] = v
		}
	}
}

// NewProject returns an empty project with sane defaults.
func NewProject(name string) *Project {
	now := time.Now()
	p := &Project{
		Version:    Version,
		ID:         NewID("prj"),
		Name:       name,
		BPM:        120,
		TimeSigNum: 4,
		TimeSigDen: 4,
		SampleRate: 48000,
		MasterGain: 0.8,
		Loop:       Loop{Start: 0, End: 16},
		Metronome:  Metronome{Level: 0.6},
		Created:    now,
		Modified:   now,
	}
	return p
}

var idCounter uint64

// NewID returns a short unique id with a readable prefix.
func NewID(prefix string) string {
	var b [5]byte
	if _, err := rand.Read(b[:]); err != nil {
		idCounter++
		return prefix + "-" + hex.EncodeToString([]byte{byte(idCounter), byte(idCounter >> 8)})
	}
	return prefix + "-" + hex.EncodeToString(b[:])
}

// BeatToSeconds converts beats to seconds at bpm.
func BeatToSeconds(beat, bpm float64) float64 {
	if bpm <= 0 {
		bpm = 120
	}
	return beat * 60 / bpm
}

// SecondsToBeat converts seconds to beats at bpm.
func SecondsToBeat(sec, bpm float64) float64 { return sec * bpm / 60 }

// ParseNoteName turns "C4" or "F#3" into a MIDI key. Returns -1 when invalid.
func ParseNoteName(s string) int {
	if s == "" {
		return -1
	}
	base := map[byte]int{'C': 0, 'D': 2, 'E': 4, 'F': 5, 'G': 7, 'A': 9, 'B': 11}
	c := strings.ToUpper(s[:1])[0]
	semi, ok := base[c]
	if !ok {
		return -1
	}
	rest := s[1:]
	if strings.HasPrefix(rest, "#") {
		semi++
		rest = rest[1:]
	} else if strings.HasPrefix(rest, "b") {
		semi--
		rest = rest[1:]
	}
	oct := 0
	for i := 0; i < len(rest); i++ {
		if rest[i] < '0' || rest[i] > '9' {
			return -1
		}
		oct = oct*10 + int(rest[i]-'0')
	}
	key := (oct+1)*12 + semi
	if key < 0 || key > 127 {
		return -1
	}
	return key
}

// NoteName renders a MIDI key as a name.
func NoteName(key int) string {
	names := [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	if key < 0 || key > 127 {
		return "?"
	}
	return names[key%12] + itoa(key/12-1)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
