package session

import (
	"math"
	"testing"
	"time"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
)

// punchFrames is what one beat is worth at the project's rate: 48 kHz at
// 120 BPM is 24000 frames.
const punchFrames = 24000

func takeInput(frames int) func(id, sr int) (audio.Input, error) {
	return func(id, sr int) (audio.Input, error) {
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, frames*2)}}, nil
	}
}

// TestPunchKeepsOnlyTheRange: the clip starts at `from` and the file holds the
// range, not the take with silence around it.
func TestPunchKeepsOnlyTheRange(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Engine().Seek(8)
	s.openInput = takeInput(punchFrames * 4) // four beats captured
	from, to := 8.5, 9.5
	if _, err := s.RecordStartOpts(RecordOptions{CountIn: -1, From: &from, To: &to}); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if len(tr.Clips) != 1 {
		t.Fatalf("clips: %d", len(tr.Clips))
	}
	c := tr.Clips[0]
	if math.Abs(c.Start-8.5) > 1e-6 {
		t.Errorf("clip starts at %.4f, want 8.5", c.Start)
	}
	src, err := audio.ReadWAV(c.Audio.Path)
	if err != nil {
		t.Fatal(err)
	}
	// 0.5 beats in, 1 beat kept.
	if src.Frames != punchFrames {
		t.Errorf("take holds %d frames, want %d", src.Frames, punchFrames)
	}
}

// TestPunchThatMissesTheTakeFails: an empty range must not land a clip and must
// not move the transport.
func TestPunchThatMissesTheTakeFails(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Engine().Seek(8)
	s.openInput = takeInput(punchFrames)
	from, to := 8.5, 8.0
	if _, err := s.RecordStartOpts(RecordOptions{CountIn: -1, From: &from, To: &to}); err == nil {
		t.Fatal("empty punch range was accepted")
	}
	if s.Recording() {
		t.Fatal("session thinks it is recording")
	}
	if len(tr.Clips) != 0 {
		t.Fatalf("clips: %d", len(tr.Clips))
	}
	if got := s.Engine().Beat(); got != 8 {
		t.Errorf("transport moved to %.2f, want 8", got)
	}
}

// TestLoopPassesLandAsSeparateClips: two wraps are two clips, and one undo takes
// the whole performance away.
func TestLoopPassesLandAsSeparateClips(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Project().Loop = model.Loop{Enabled: true, Start: 4, End: 8}

	rec := &recording{track: tr.ID, kind: model.TrackAudio, startBeat: 8, roundStart: 8,
		open: map[int]float64{}, done: make(chan struct{}), quit: make(chan struct{})}
	data := make([]float32, punchFrames*2)

	rec.chunks = data
	s.rotateTake(rec)
	rec.chunks = data
	s.rotateTake(rec)

	if len(tr.Clips) != 2 {
		t.Fatalf("clips: %d, want one per pass", len(tr.Clips))
	}
	if tr.Clips[0].Start != 8 || tr.Clips[1].Start != 4 {
		t.Errorf("passes at %.2f and %.2f, want 8 then the loop start 4", tr.Clips[0].Start, tr.Clips[1].Start)
	}
	if tr.Clips[0].Audio.Path == tr.Clips[1].Audio.Path {
		t.Error("two passes share one file")
	}
	// One undo covers the performance, not one per pass.
	if !s.Undo() {
		t.Fatal("undo refused")
	}
	if got := len(s.Project().Track(tr.ID).Clips); got != 0 {
		t.Errorf("%d clips survived one undo", got)
	}
}

// TestArmedOptionsPunchToTheLoop: the window's record button follows the
// inspector switch, and the bridge/CLI pass the same struct.
func TestArmedOptionsPunchToTheLoop(t *testing.T) {
	s := recordSession(t)
	if o := s.ArmedRecordOptions(); o.From != nil || o.To != nil {
		t.Fatalf("punch off but options carry a range: %+v", o)
	}
	s.Project().Loop = model.Loop{Enabled: true, Start: 4, End: 8}
	s.SetPunchToLoop(true)
	o := s.ArmedRecordOptions()
	if o.From == nil || o.To == nil || *o.From != 4 || *o.To != 8 {
		t.Fatalf("options = %+v, want the loop range 4–8", o)
	}
	// A disabled loop means an open take, not a punch to a stale range.
	s.Project().Loop.Enabled = false
	if o := s.ArmedRecordOptions(); o.From != nil {
		t.Error("a disabled loop still punched")
	}
}

// TestOutputLatencyComesFromTheBackend: a backend that reports a queue produces
// a duration; one that cannot report produces zero instead of an error.
func TestOutputLatencyComesFromTheBackend(t *testing.T) {
	e := audio.NewEngine(48000, plugins.NewRegistry())
	if got := e.OutputLatency(); got != 0 {
		t.Errorf("no backend: %v, want 0", got)
	}
	e.SetBackend(latentBackend{frames: 3072})
	if got := e.OutputLatency(); got != 64*time.Millisecond {
		t.Errorf("latency = %v, want 64ms", got)
	}
}

type latentBackend struct{ frames int }

func (b latentBackend) Start(sr int, render func([]float32, int)) error { return nil }
func (b latentBackend) Stop()                                          {}
func (b latentBackend) Name() string                                   { return "latent" }
func (b latentBackend) OutputLatencyFrames() int                       { return b.frames }

// TestPunchStopsLoopRotation: a punched take is a single window, so a wrap
// under it must not cut a pass.
func TestPunchStopsLoopRotation(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Project().Loop = model.Loop{Enabled: true, Start: 0, End: 4}
	s.Engine().Seek(0)
	s.openInput = takeInput(punchFrames * 2)
	from, to := 0.25, 1.75
	if _, err := s.RecordStartOpts(RecordOptions{CountIn: -1, From: &from, To: &to}); err != nil {
		t.Fatalf("record start: %v", err)
	}
	// A wrap the watcher would normally take as a new pass.
	s.Engine().Seek(0.1)
	time.Sleep(40 * time.Millisecond)
	if len(tr.Clips) != 0 {
		t.Fatalf("a punched take was cut into %d passes", len(tr.Clips))
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if len(tr.Clips) != 1 {
		t.Fatalf("clips: %d, want one punched pass", len(tr.Clips))
	}
}
