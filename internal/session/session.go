// Package session is Wisp's application state: the open project, selection,
// undo history and every action the UI and the agent bridge can perform. It has
// no UI dependency, so the whole model is testable without a window.
package session

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/formats"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
	"github.com/neko233-com/wisp/internal/sound"
)

// LogLine is one entry in the agent console.
type LogLine struct {
	At   time.Time
	Kind string // "user", "agent", "system", "error"
	Text string
}

// Session is the whole app state.
type Session struct {
	mu     sync.Mutex
	queue  []pending
	execMu sync.Mutex // serializes document edits from the UI and the bridge
	msgMu  sync.Mutex // guards notice and log lines
	engine *audio.Engine
	reg    *plugins.Registry
	proj   *model.Project
	path   string
	dirty  bool

	SelTrack string
	SelClip  string
	Zoom     float64 // pixels per beat
	Scroll   float64 // beats
	Tab      int
	PianoKey int
	Log      []LogLine

	undo [][]byte
	redo [][]byte

	recMu sync.Mutex
	rec   *recording
	dev   DeviceSettings
	// devPath is where dev is written; a test points it at a temp dir so it
	// never edits the machine's real choice.
	devPath string
	// takeSeq numbers the files of one session, so the passes of a loop
	// performance never collide on a name.
	takeSeq int
	// punchToLoop is the window's record switch: while on, the record button
	// punches to the loop range instead of recording open-ended.
	punchToLoop bool

	// Device hooks. nil means "ask the platform". Tests and a future settings
	// panel replace them instead of reaching for a global.
	openInput func(id, sr int) (audio.Input, error)
	openMIDI  func(id int, fn func(audio.MIDIEvent)) (audio.MIDIInput, error)

	notice   string
	noticeAt time.Time
	// Notify asks the UI to repaint. Set by the view layer.
	Notify func()
}

type pending struct {
	fn   func() (string, error)
	done chan result
}

type result struct {
	text string
	err  error
}

// New builds a session with the starter project.
func New(reg *plugins.Registry) *Session {
	s := &Session{
		reg:      reg,
		Zoom:     44,
		SelTrack: "",
		PianoKey: 60,
		dev:      loadDevices(),
		devPath:  devicesPath(),
	}
	// The saved monitor choice is the current one: a switch that says "on" while
	// the engine says "off" makes state lie to the agent reading it.
	s.proj = starter()
	s.engine = audio.NewEngine(s.proj.SampleRate, reg)
	s.engine.Monitor(s.dev.Monitor)
	// The saved backend choice has to be in the audio package before the first
	// Play, because that is where the device stack is chosen.
	audio.ConfigureOutput(s.dev.Backend, s.dev.Output)
	s.engine.SetBackend(audio.NewBackend())
	s.engine.Sync(s.proj)
	if len(s.proj.Tracks) > 0 {
		s.SelTrack = s.proj.Tracks[0].ID
	}
	s.Logf("system", "Wisp ready · %d plugins · %d built-in demos", len(reg.List("")), len(demo.All()))
	return s
}

func starter() *model.Project {
	p := model.NewProject("Untitled")
	p.BPM = 120
	p.Loop = model.Loop{Enabled: false, Start: 0, End: 16}
	drums := &model.Track{ID: model.NewID("trk"), Name: "Drums", Kind: model.TrackMIDI,
		Color: "#ff6b81", Volume: 0.85, Height: 84,
		Instrument: model.Instrument{Plugin: "wisp.drums", Params: map[string]float64{"gain": 0.9, "tune": 0, "decay": 1, "snap": 0.4}},
		Automation: map[string]*model.Envelope{}}
	drums.Clips = []*model.Clip{{ID: model.NewID("clp"), Name: "Beat", Kind: model.ClipMIDI, Start: 0, Length: 16, Gain: 1,
		Notes: []model.Note{
			{Start: 0, Length: 0.25, Key: 36, Vel: 1}, {Start: 2, Length: 0.25, Key: 36, Vel: 0.9},
			{Start: 1, Length: 0.25, Key: 38, Vel: 0.8}, {Start: 3, Length: 0.25, Key: 38, Vel: 0.85},
			{Start: 0, Length: 0.2, Key: 42, Vel: 0.5}, {Start: 0.5, Length: 0.2, Key: 42, Vel: 0.35},
			{Start: 1, Length: 0.2, Key: 42, Vel: 0.5}, {Start: 1.5, Length: 0.2, Key: 42, Vel: 0.35},
			{Start: 2, Length: 0.2, Key: 42, Vel: 0.5}, {Start: 2.5, Length: 0.2, Key: 42, Vel: 0.35},
			{Start: 3, Length: 0.2, Key: 42, Vel: 0.5}, {Start: 3.5, Length: 0.2, Key: 42, Vel: 0.35},
			{Start: 4, Length: 0.25, Key: 36, Vel: 1}, {Start: 6, Length: 0.25, Key: 36, Vel: 0.9},
			{Start: 5, Length: 0.25, Key: 38, Vel: 0.8}, {Start: 7, Length: 0.25, Key: 38, Vel: 0.85},
		}},
	}
	synth := &model.Track{ID: model.NewID("trk"), Name: "Keys", Kind: model.TrackMIDI,
		Color: "#6ea8fe", Volume: 0.75, Height: 84,
		Instrument: model.Instrument{Plugin: "wisp.synth", Params: map[string]float64{
			"wave": 0, "detune": 0.2, "mix": 0.4, "sub": 0.2, "cutoff": 2200, "reso": 0.8,
			"attack": 0.01, "decay": 0.3, "sustain": 0.5, "release": 0.4, "gain": 0.6,
		}},
		Automation: map[string]*model.Envelope{},
		FX: []model.FXSlot{{ID: model.NewID("fx"), Plugin: "wisp.reverb", Mix: 1,
			Params: map[string]float64{"mix": 0.25, "damp": 0.4, "predelay": 0.02}}},
	}
	synth.Clips = []*model.Clip{{ID: model.NewID("clp"), Name: "Chords", Kind: model.ClipMIDI, Start: 0, Length: 16, Gain: 1,
		Notes: []model.Note{
			{Start: 0, Length: 3.6, Key: 57, Vel: 0.7}, {Start: 0, Length: 3.6, Key: 60, Vel: 0.7}, {Start: 0, Length: 3.6, Key: 64, Vel: 0.7},
			{Start: 4, Length: 3.6, Key: 53, Vel: 0.7}, {Start: 4, Length: 3.6, Key: 57, Vel: 0.7}, {Start: 4, Length: 3.6, Key: 60, Vel: 0.7},
			{Start: 8, Length: 3.6, Key: 55, Vel: 0.7}, {Start: 8, Length: 3.6, Key: 59, Vel: 0.7}, {Start: 8, Length: 3.6, Key: 62, Vel: 0.7},
			{Start: 12, Length: 3.6, Key: 57, Vel: 0.7}, {Start: 12, Length: 3.6, Key: 60, Vel: 0.7}, {Start: 12, Length: 3.6, Key: 64, Vel: 0.7},
		}},
	}
	p.Tracks = []*model.Track{drums, synth}
	p.MasterFX = []model.FXSlot{{ID: model.NewID("fx"), Plugin: "wisp.limiter", Mix: 1,
		Params: map[string]float64{"ceiling": -0.4, "release": 0.12}}}
	return p
}

// Registry returns the plugin registry.
func (s *Session) Registry() *plugins.Registry { return s.reg }

// Engine returns the audio engine.
func (s *Session) Engine() *audio.Engine { return s.engine }

// Project returns the open project.
func (s *Session) Project() *model.Project { return s.proj }

// Path returns the project file path.
func (s *Session) Path() string { return s.path }

// Dirty reports unsaved changes.
func (s *Session) Dirty() bool { return s.dirty }

// Notice returns a transient status message.
func (s *Session) Notice() string {
	s.msgMu.Lock()
	defer s.msgMu.Unlock()
	if time.Since(s.noticeAt) > 4*time.Second {
		return ""
	}
	return s.notice
}

// SetNotice shows a transient message.
func (s *Session) SetNotice(text string) {
	s.msgMu.Lock()
	s.notice = text
	s.noticeAt = time.Now()
	s.msgMu.Unlock()
}

// Logf appends a console line.
func (s *Session) Logf(kind, format string, args ...any) {
	line := LogLine{At: time.Now(), Kind: kind, Text: fmt.Sprintf(format, args...)}
	s.msgMu.Lock()
	s.Log = append(s.Log, line)
	if len(s.Log) > 300 {
		s.Log = s.Log[len(s.Log)-300:]
	}
	s.msgMu.Unlock()
}

// Touch marks the project dirty, syncs the engine and repaints.
func (s *Session) Touch() {
	s.dirty = true
	s.engine.Sync(s.proj)
	if s.Notify != nil {
		s.Notify()
	}
}

// Call runs fn on the UI thread from any goroutine. Commands that block (an
// offline render, a slow plugin scan) belong on Exec's own goroutine instead.
func (s *Session) Call(fn func() (string, error)) (string, error) {
	ch := make(chan result, 1)
	s.mu.Lock()
	s.queue = append(s.queue, pending{fn: fn, done: ch})
	s.mu.Unlock()
	if s.Notify != nil {
		s.Notify()
	}
	select {
	case r := <-ch:
		return r.text, r.err
	case <-time.After(15 * time.Second):
		return "", errors.New("wisp: UI did not answer in time")
	}
}

// Drain runs queued calls. The view calls it once per frame.
func (s *Session) Drain() {
	s.mu.Lock()
	q := s.queue
	s.queue = nil
	s.mu.Unlock()
	for _, p := range q {
		s.execMu.Lock()
		text, err := p.fn()
		s.execMu.Unlock()
		p.done <- result{text: text, err: err}
	}
}

// PushUndo snapshots the project before a destructive edit.
func (s *Session) PushUndo() {
	data, err := json.Marshal(s.proj)
	if err != nil {
		return
	}
	s.undo = append(s.undo, data)
	if len(s.undo) > 40 {
		s.undo = s.undo[1:]
	}
	s.redo = nil
}

// Undo restores the previous snapshot.
func (s *Session) Undo() bool {
	if len(s.undo) == 0 {
		return false
	}
	cur, _ := json.Marshal(s.proj)
	s.redo = append(s.redo, cur)
	data := s.undo[len(s.undo)-1]
	s.undo = s.undo[:len(s.undo)-1]
	s.restore(data)
	return true
}

// Redo reapplies an undone edit.
func (s *Session) Redo() bool {
	if len(s.redo) == 0 {
		return false
	}
	cur, _ := json.Marshal(s.proj)
	s.undo = append(s.undo, cur)
	data := s.redo[len(s.redo)-1]
	s.redo = s.redo[:len(s.redo)-1]
	s.restore(data)
	return true
}

func (s *Session) restore(data []byte) {
	var p model.Project
	if err := json.Unmarshal(data, &p); err != nil {
		return
	}
	p.Repair()
	s.proj = &p
	s.fixSelection()
	s.engine.SetSampleRate(p.SampleRate)
	s.engine.Sync(s.proj)
	s.dirty = true
	if s.Notify != nil {
		s.Notify()
	}
}

func (s *Session) fixSelection() {
	if s.proj.Track(s.SelTrack) == nil {
		s.SelTrack = ""
		if len(s.proj.Tracks) > 0 {
			s.SelTrack = s.proj.Tracks[0].ID
		}
	}
	if s.SelTrack != "" {
		found := false
		for _, c := range s.proj.Track(s.SelTrack).Clips {
			if c.ID == s.SelClip {
				found = true
				break
			}
		}
		if !found {
			s.SelClip = ""
		}
	}
}

// SelectedTrack returns the selected track, or nil.
func (s *Session) SelectedTrack() *model.Track { return s.proj.Track(s.SelTrack) }

// SelectedClip returns the selected clip, or nil.
func (s *Session) SelectedClip() *model.Clip {
	t := s.SelectedTrack()
	if t == nil {
		return nil
	}
	for _, c := range t.Clips {
		if c.ID == s.SelClip {
			return c
		}
	}
	return nil
}

// SelectTrack selects a track and clears the clip selection.
func (s *Session) SelectTrack(id string) {
	s.SelTrack = id
	s.SelClip = ""
}

// SelectClip selects a clip and its track.
func (s *Session) SelectClip(trackID, clipID string) {
	s.SelTrack = trackID
	s.SelClip = clipID
}

// NewProject replaces the document with an empty one.
func (s *Session) NewProject() {
	s.PushUndo()
	s.proj = starter()
	s.proj.Name = "Untitled"
	s.path = ""
	s.dirty = false
	s.fixSelection()
	s.engine.SetSampleRate(s.proj.SampleRate)
	s.engine.Sync(s.proj)
	s.SetNotice("New project")
}

// Open loads a .wisp file.
func (s *Session) Open(path string) error {
	p, err := formats.Import(path)
	if err != nil {
		return err
	}
	s.proj = p
	s.path = path
	s.dirty = DetectForeign(path)
	s.fixSelection()
	s.engine.SetSampleRate(p.SampleRate)
	s.engine.Sync(p)
	if s.dirty {
		s.Logf("system", "Imported %s (%s) — save as .wisp to keep Wisp-only data", filepath.Base(path), strings.ToUpper(filepath.Ext(path)))
	} else {
		s.Logf("system", "Opened %s", filepath.Base(path))
	}
	return nil
}

// OpenProject replaces the document with an in-memory project (CLI convert).
func (s *Session) OpenProject(p *model.Project) error {
	if p == nil {
		return errors.New("wisp: nil project")
	}
	s.proj = p
	s.path = ""
	s.dirty = true
	s.fixSelection()
	s.engine.SetSampleRate(p.SampleRate)
	s.engine.Sync(p)
	return nil
}

// DetectForeign reports whether a path is a format that cannot hold every Wisp
// field, so opening it should prompt a save-as rather than pretending it is a
// native project.
func DetectForeign(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case model.Ext:
		return false
	}
	return true
}

// Save writes the project, defaulting to Save As when unnamed.
func (s *Session) Save() (string, error) {
	path := s.path
	if path == "" {
		home, _ := os.UserHomeDir()
		path = filepath.Join(home, "Documents", "Wisp", s.proj.Name+model.Ext)
	}
	return s.SaveAs(path)
}

// SaveAs writes the project to path.
func (s *Session) SaveAs(path string) (string, error) {
	path = model.EnsureExt(path)
	if err := model.Save(path, s.proj); err != nil {
		return "", err
	}
	s.path = path
	s.dirty = false
	s.Logf("system", "Saved %s", path)
	return path, nil
}

// Autosave writes a recovery copy when the project changed.
func (s *Session) Autosave() {
	if !s.dirty {
		return
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return
	}
	path := filepath.Join(dir, "Wisp", "autosave.wisp")
	if err := model.Save(path, s.proj); err != nil {
		return
	}
	s.Logf("system", "Autosaved recovery copy")
}

// LoadDemo opens a built-in demo.
func (s *Session) LoadDemo(id string) error {
	p, ok := demo.ByID(id)
	if !ok {
		return fmt.Errorf("no demo %q", id)
	}
	s.PushUndo()
	s.proj = p
	s.path = ""
	s.dirty = true
	s.SelTrack = ""
	s.SelClip = ""
	s.Scroll = 0
	s.engine.SetSampleRate(p.SampleRate)
	s.engine.Sync(p)
	s.Stop()
	s.Logf("agent", "Loaded demo %s", p.Name)
	return nil
}

// AddTrack appends a track and selects it.
func (s *Session) AddTrack(name string, kind model.TrackKind, instrument string) *model.Track {
	if name == "" {
		name = fmt.Sprintf("Track %d", len(s.proj.Tracks)+1)
	}
	if kind == "" {
		kind = model.TrackMIDI
	}
	t := &model.Track{
		ID: model.NewID("trk"), Name: name, Kind: kind,
		Color: pickColor(len(s.proj.Tracks)), Volume: 0.8, Height: 84,
		Automation: map[string]*model.Envelope{},
	}
	if kind == model.TrackMIDI {
		if instrument == "" {
			instrument = "wisp.synth"
		}
		t.Instrument = model.Instrument{Plugin: instrument, Params: map[string]float64{}}
		for _, spec := range sound.InstrumentSpecs(instrument) {
			t.Instrument.Params[spec.ID] = spec.Default
		}
	}
	s.PushUndo()
	s.proj.Tracks = append(s.proj.Tracks, t)
	s.SelTrack = t.ID
	s.SelClip = ""
	s.Touch()
	s.Logf("agent", "Added track %s", name)
	return t
}

// RemoveTrack deletes a track and its clips.
func (s *Session) RemoveTrack(id string) bool {
	idx := s.proj.TrackIndex(id)
	if idx < 0 {
		return false
	}
	s.PushUndo()
	s.proj.Tracks = append(s.proj.Tracks[:idx], s.proj.Tracks[idx+1:]...)
	for _, t := range s.proj.Tracks {
		if t.ParentID == id {
			t.ParentID = ""
		}
	}
	s.fixSelection()
	s.Touch()
	s.Logf("agent", "Removed track")
	return true
}

// AddClip creates an empty clip on a track.
func (s *Session) AddClip(trackID string, start, length float64) (*model.Clip, error) {
	t := s.proj.Track(trackID)
	if t == nil {
		return nil, fmt.Errorf("unknown track %q", trackID)
	}
	if length <= 0 {
		length = 4
	}
	kind := model.ClipMIDI
	if t.Kind == model.TrackAudio {
		kind = model.ClipAudio
	}
	c := &model.Clip{ID: model.NewID("clp"), Name: "Clip", Kind: kind, Start: start, Length: length, Gain: 1}
	s.PushUndo()
	t.Clips = append(t.Clips, c)
	s.SelTrack = t.ID
	s.SelClip = c.ID
	s.Touch()
	return c, nil
}

// AddNote appends a note to a MIDI clip.
func (s *Session) AddNote(trackID, clipID string, key int, start, length, vel float64) error {
	t := s.proj.Track(trackID)
	if t == nil {
		return fmt.Errorf("unknown track %q", trackID)
	}
	var found *model.Clip
	for _, c := range t.Clips {
		if c.ID == clipID {
			found = c
		}
	}
	if found == nil {
		return fmt.Errorf("unknown clip %q", clipID)
	}
	if length <= 0 {
		length = 0.25
	}
	if vel <= 0 {
		vel = 0.8
	}
	found.Notes = append(found.Notes, model.Note{Start: start, Length: length, Key: key, Vel: vel})
	found.SortNotes()
	s.Touch()
	return nil
}

// AddFX inserts a plugin at the end of a track's chain, or the master chain
// when target is "master".
func (s *Session) AddFX(target, pluginID string) error {
	d, ok := s.reg.Get(pluginID)
	if !ok {
		return fmt.Errorf("unknown plugin %q", pluginID)
	}
	slot := model.FXSlot{ID: model.NewID("fx"), Plugin: pluginID, Mix: 1, Params: map[string]float64{}}
	for _, spec := range d.Params {
		slot.Params[spec.ID] = spec.Default
	}
	s.PushUndo()
	if target == "master" || target == "" {
		s.proj.MasterFX = append(s.proj.MasterFX, slot)
	} else {
		t := s.proj.Track(target)
		if t == nil {
			return fmt.Errorf("unknown track %q", target)
		}
		t.FX = append(t.FX, slot)
	}
	s.Touch()
	s.Logf("agent", "Added %s to %s", d.Name, target)
	return nil
}

// RemoveFX removes a slot by index.
func (s *Session) RemoveFX(target string, index int) {
	s.PushUndo()
	if target == "master" || target == "" {
		if index >= 0 && index < len(s.proj.MasterFX) {
			s.proj.MasterFX = append(s.proj.MasterFX[:index], s.proj.MasterFX[index+1:]...)
		}
	} else if t := s.proj.Track(target); t != nil {
		if index >= 0 && index < len(t.FX) {
			t.FX = append(t.FX[:index], t.FX[index+1:]...)
		}
	}
	s.Touch()
}

// SetBPM changes tempo.
func (s *Session) SetBPM(bpm float64) {
	if bpm < 20 {
		bpm = 20
	}
	if bpm > 300 {
		bpm = 300
	}
	s.proj.BPM = bpm
	s.Touch()
}

// Play starts the transport.
func (s *Session) Play() {
	if err := s.engine.Play(); err != nil {
		s.SetNotice("Audio device: " + err.Error())
		s.Logf("error", "Playback failed: %v", err)
		return
	}
	s.Logf("system", "Playing")
}

// Pause stops output but keeps the playhead.
func (s *Session) Pause() {
	s.engine.Pause()
	s.Logf("system", "Paused")
}

// Stop pauses and rewinds.
func (s *Session) Stop() {
	s.engine.Stop()
}

// TogglePlay flips transport state.
func (s *Session) TogglePlay() {
	if s.engine.Playing() {
		s.Pause()
		return
	}
	s.Play()
}

// Seek moves the playhead.
func (s *Session) Seek(beat float64) {
	if beat < 0 {
		beat = 0
	}
	s.engine.Seek(beat)
}

// Export renders the project to WAV on the calling goroutine.
func (s *Session) Export(path string) (float64, error) {
	from := 0.0
	to := s.proj.Length()
	if s.proj.Loop.Enabled && s.proj.Loop.End > s.proj.Loop.Start {
		from, to = s.proj.Loop.Start, s.proj.Loop.End
	}
	sec, err := audio.RenderOffline(s.proj, s.reg, from, to, path)
	if err != nil {
		return 0, err
	}
	s.SetNotice(fmt.Sprintf("Rendered %.1fs to %s", sec, filepath.Base(path)))
	s.Logf("agent", "Rendered %s (%.1fs)", path, sec)
	return sec, nil
}

// RenderAsync renders a copy of the project in the background so neither the
// UI nor an agent request waits for the whole song to bounce.
func (s *Session) RenderAsync(path string) {
	s.execMu.Lock()
	snap := s.snapshotLocked()
	s.execMu.Unlock()
	s.renderSnapshot(snap, path)
}

func (s *Session) renderSnapshot(snap *model.Project, path string) {
	if snap == nil {
		return
	}
	from := 0.0
	to := snap.Length()
	if snap.Loop.Enabled && snap.Loop.End > snap.Loop.Start {
		from, to = snap.Loop.Start, snap.Loop.End
	}
	s.SetNotice("Rendering " + filepath.Base(path) + " …")
	s.Logf("agent", "Rendering %s", filepath.Base(path))
	go func() {
		sec, err := audio.RenderOffline(snap, s.reg, from, to, path)
		if err != nil {
			s.SetNotice("Render failed: " + err.Error())
			s.Logf("error", "render %s: %v", path, err)
			return
		}
		s.SetNotice(fmt.Sprintf("Rendered %.1fs to %s", sec, filepath.Base(path)))
		s.Logf("agent", "Rendered %s (%.1fs)", path, sec)
		if s.Notify != nil {
			s.Notify()
		}
	}()
}

// snapshotLocked deep-copies the project for a background render. Callers hold
// execMu.
func (s *Session) snapshotLocked() *model.Project {
	data, err := json.Marshal(s.proj)
	if err != nil {
		return s.proj
	}
	var cp model.Project
	if err := json.Unmarshal(data, &cp); err != nil {
		return s.proj
	}
	return &cp
}

// ImportAudio adds an audio file as a clip on a new or existing audio track.
func (s *Session) ImportAudio(path string, trackID string) error {
	ref, err := statAudio(path)
	if err != nil {
		return err
	}
	t := s.proj.Track(trackID)
	if t == nil || t.Kind != model.TrackAudio {
		t = s.AddTrack(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), model.TrackAudio, "")
	}
	start := 0.0
	for _, c := range t.Clips {
		if c.End() > start {
			start = c.End()
		}
	}
	clip := &model.Clip{
		ID: model.NewID("clp"), Name: ref.Name, Kind: model.ClipAudio,
		Start: start, Length: float64(ref.Frames) / float64(ref.SampleRate) * s.proj.BPM / 60,
		Gain: 1, Audio: ref,
	}
	s.PushUndo()
	t.Clips = append(t.Clips, clip)
	s.SelTrack = t.ID
	s.SelClip = clip.ID
	s.Touch()
	s.Logf("agent", "Imported %s", ref.Name)
	return nil
}

func statAudio(path string) (*model.AudioRef, error) {
	src, err := audio.ReadWAV(path)
	if err != nil {
		return nil, err
	}
	return &model.AudioRef{Path: path, Name: filepath.Base(path), SampleRate: src.SampleRate,
		Channels: 2, Frames: src.Frames}, nil
}

var palette = []string{"#ff6b81", "#ffb347", "#f7d154", "#39d0a6", "#5ad2ff", "#6ea8fe", "#a78bfa", "#f472b6"}

func pickColor(i int) string { return palette[i%len(palette)] }

// RenderThen renders the snapshot to wav and runs then on the render goroutine
// right after it returns. This is how mp3 export chains a transcode without a
// second read of the project or a race against the writer.
func (s *Session) RenderThen(path string, then func() error, label string) {
	s.execMu.Lock()
	snap := s.snapshotLocked()
	s.execMu.Unlock()
	if snap == nil {
		return
	}
	from := 0.0
	to := snap.Length()
	if snap.Loop.Enabled && snap.Loop.End > snap.Loop.Start {
		from, to = snap.Loop.Start, snap.Loop.End
	}
	s.SetNotice("Rendering " + filepath.Base(label) + " …")
	go func() {
		sec, err := audio.RenderOffline(snap, s.reg, from, to, path)
		if err != nil {
			s.SetNotice("Render failed: " + err.Error())
			s.Logf("error", "render %s: %v", path, err)
			return
		}
		if err := then(); err != nil {
			s.SetNotice("Export failed: " + err.Error())
			s.Logf("error", "export %s: %v", label, err)
			if s.Notify != nil {
				s.Notify()
			}
			return
		}
		s.SetNotice(fmt.Sprintf("Rendered %.1fs to %s", sec, filepath.Base(label)))
		s.Logf("agent", "Rendered %s (%.1fs)", label, sec)
		if s.Notify != nil {
			s.Notify()
		}
	}()
}
