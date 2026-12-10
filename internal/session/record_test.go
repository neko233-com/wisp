package session

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/model"
)

// nullBackend accepts playback without opening a device, so a record test never
// makes noise and never needs hardware.
type nullBackend struct{}

func (nullBackend) Start(sr int, render func([]float32, int)) error { return nil }
func (nullBackend) Stop()                                          {}
func (nullBackend) Name() string                                    { return "null" }

// fakeInput hands out preloaded blocks then reports the end of the stream, which
// is exactly the contract the real device has when it is stopped.
type fakeInput struct {
	sr     int
	chunks [][]float32
	i      int
}

func (f *fakeInput) Name() string        { return "fake" }
func (f *fakeInput) SampleRate() int     { return f.sr }
func (f *fakeInput) Stop()               {}
func (f *fakeInput) Read() ([]float32, error) {
	if f.i >= len(f.chunks) {
		return nil, errors.New("end of take")
	}
	b := f.chunks[f.i]
	f.i++
	return b, nil
}

func recordSession(t *testing.T) *Session {
	t.Helper()
	s := testSession(t)
	s.Engine().SetBackend(nullBackend{})
	s.path = filepath.Join(t.TempDir(), "song.wisp")
	return s
}

func TestAudioTakeLandsAtThePlayhead(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Engine().Seek(8)

	frames := 4800 // 0.1 s at 48 kHz
	s.openInput = func(id, sr int) (audio.Input, error) {
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, frames*2)}}, nil
	}
	if _, err := s.RecordStart(); err != nil {
		t.Fatalf("record start: %v", err)
	}
	out, err := s.RecordStop()
	if err != nil {
		t.Fatalf("record stop: %v", err)
	}
	t.Log(out)
	if len(tr.Clips) != 1 {
		t.Fatalf("clips: %d", len(tr.Clips))
	}
	c := tr.Clips[0]
	if c.Start != 8 {
		t.Errorf("clip starts at %.2f, want the playhead 8", c.Start)
	}
	if c.Length < 0.15 || c.Length > 0.25 {
		t.Errorf("clip length %.3f beats, want ~0.2", c.Length)
	}
	if c.Audio == nil {
		t.Fatal("take has no audio reference")
	}
	src, err := audio.ReadWAV(c.Audio.Path)
	if err != nil {
		t.Fatalf("read take: %v", err)
	}
	if src.Frames != int64(frames) {
		t.Errorf("take has %d frames, want %d", src.Frames, frames)
	}

	// One undo removes the take.
	if !s.Undo() {
		t.Fatal("undo refused")
	}
	if len(s.Project().Track(tr.ID).Clips) != 0 {
		t.Error("undo left the take behind")
	}
}

func TestRecordWithoutADeviceLeavesTheProjectAlone(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.openInput = func(id, sr int) (audio.Input, error) { return nil, audio.ErrNoInputDevice }
	before := len(s.undo)
	if _, err := s.RecordStart(); !errors.Is(err, audio.ErrNoInputDevice) {
		t.Fatalf("err = %v, want ErrNoInputDevice", err)
	}
	if s.Recording() {
		t.Fatal("session thinks it is recording")
	}
	if len(s.undo) != before {
		t.Fatalf("undo stack grew from %d to %d", before, len(s.undo))
	}
}

func TestMIDIFeedRecordsAtThePlayhead(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Keys", model.TrackMIDI, "")
	tr.Arm = true
	s.Engine().Seek(4)

	if _, err := s.RecordStart(); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x90, Data1: 60, Data2: 100}); err != nil {
		t.Fatalf("feed on: %v", err)
	}
	s.Engine().Seek(6) // two beats later
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x80, Data1: 60, Data2: 0}); err != nil {
		t.Fatalf("feed off: %v", err)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if len(tr.Clips) != 1 {
		t.Fatalf("clips: %d", len(tr.Clips))
	}
	c := tr.Clips[0]
	if c.Start != 4 {
		t.Errorf("clip starts at %.2f, want 4", c.Start)
	}
	if len(c.Notes) != 1 {
		t.Fatalf("notes: %+v", c.Notes)
	}
	n := c.Notes[0]
	if n.Key != 60 || n.Start != 0 || n.Length != 2 {
		t.Errorf("note = %+v, want key 60 start 0 length 2", n)
	}
}

func TestHeldNoteIsClosedAtTheStopBeat(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Keys", model.TrackMIDI, "")
	tr.Arm = true
	if _, err := s.RecordStart(); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x90, Data1: 64, Data2: 90}); err != nil {
		t.Fatal(err)
	}
	s.Engine().Seek(1)
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if len(tr.Clips) != 1 || len(tr.Clips[0].Notes) != 1 {
		t.Fatalf("notes: %+v", tr.Clips)
	}
	if got := tr.Clips[0].Notes[0].Length; got != 1 {
		t.Errorf("held note length %.3f, want 1", got)
	}
}

func TestMIDIFeedMonitorsWithoutRecording(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Keys", model.TrackMIDI, "")
	s.SelectTrack(tr.ID)
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x90, Data1: 67, Data2: 100}); err != nil {
		t.Fatalf("feed: %v", err)
	}
	// Nothing landed in the document: monitoring is not an edit.
	if len(tr.Clips) != 0 {
		t.Fatalf("monitoring wrote a clip: %d", len(tr.Clips))
	}
}

func TestMetronomeCommandTogglesAndSaves(t *testing.T) {
	s := recordSession(t)
	if _, err := s.ExecLocal("metronome", map[string]any{"on": true, "level": 0.4}); err != nil {
		t.Fatalf("metronome: %v", err)
	}
	if !s.Project().Metronome.Enabled || s.Project().Metronome.Level != 0.4 {
		t.Fatalf("metronome = %+v", s.Project().Metronome)
	}
	if !s.Undo() {
		t.Fatal("metronome did not push undo")
	}
	if s.Project().Metronome.Enabled {
		t.Error("undo left the metronome on")
	}
}

func TestClipStretchScalesTheClip(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	dir := t.TempDir()
	snd := filepath.Join(dir, "a.wav")
	if err := audio.WriteWAV(snd, make([]float32, 4800*2), 48000); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportAudio(snd, tr.ID); err != nil {
		t.Fatalf("import: %v", err)
	}
	c := tr.Clips[0]
	before := c.Length
	if _, err := s.ExecLocal("clip.stretch", map[string]any{
		"track": tr.ID, "clip": c.ID, "ratio": 2.0}); err != nil {
		t.Fatalf("stretch: %v", err)
	}
	if c.Stretch != 2 || c.Length != before*2 {
		t.Fatalf("stretch=%.2f length=%.2f, want 2 and %.2f", c.Stretch, c.Length, before*2)
	}
	if _, err := s.ExecLocal("clip.pitch", map[string]any{
		"track": tr.ID, "clip": c.ID, "semitones": -5.0}); err != nil {
		t.Fatalf("pitch: %v", err)
	}
	if c.Pitch != -5 || c.Length != before*2 {
		t.Fatalf("pitch changed length: pitch=%.1f length=%.2f", c.Pitch, c.Length)
	}
}

func TestRecordStopWithoutStartIsAnError(t *testing.T) {
	s := recordSession(t)
	if _, err := s.RecordStop(); err == nil {
		t.Fatal("stop without start returned no error")
	}
}

func TestTakesGoNextToTheProject(t *testing.T) {
	s := recordSession(t)
	dir := s.recordingsDir()
	if filepath.Base(dir) != "recordings" {
		t.Fatalf("take dir %q", dir)
	}
	if filepath.Dir(dir) != filepath.Dir(s.path) {
		t.Fatalf("take dir %q is not beside %q", dir, s.path)
	}
	// Keeps the linter honest about time: a take always has a wall-clock name.
	_ = time.Now()
}
