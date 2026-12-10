package session

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
)

func testSession(t *testing.T) *Session {
	t.Helper()
	s := New(plugins.NewRegistry())
	// Tests never inherit this machine's device choice: a developer with a USB
	// interface selected must not change what CI records.
	s.dev = DeviceSettings{Audio: -1, MIDI: -1}
	s.devPath = filepath.Join(t.TempDir(), "devices.json")
	return s
}

func midiClip(t *testing.T, s *Session) (*model.Track, *model.Clip) {
	t.Helper()
	tr := s.AddTrack("Lead", model.TrackMIDI, "")
	c, err := s.AddClip(tr.ID, 0, 4)
	if err != nil {
		t.Fatalf("add clip: %v", err)
	}
	return tr, c
}

// A split must leave the source in place and move the later notes into the new
// clip, rebased so they still play at the same absolute beat.
func TestSplitClipMIDIRebasesNotes(t *testing.T) {
	s := testSession(t)
	tr, c := midiClip(t, s)
	if err := s.AddNote(tr.ID, c.ID, 60, 0.5, 0.5, 0.8); err != nil {
		t.Fatal(err)
	}
	if err := s.AddNote(tr.ID, c.ID, 62, 2.5, 0.5, 0.8); err != nil {
		t.Fatal(err)
	}

	right, err := s.SplitClip(tr.ID, c.ID, 2)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	if c.Length != 2 || right.Length != 2 {
		t.Fatalf("lengths: left=%v right=%v", c.Length, right.Length)
	}
	if right.Start != 2 {
		t.Fatalf("right starts at %v", right.Start)
	}
	if len(c.Notes) != 1 || c.Notes[0].Key != 60 {
		t.Fatalf("left notes: %+v", c.Notes)
	}
	if len(right.Notes) != 1 || right.Notes[0].Key != 62 {
		t.Fatalf("right notes: %+v", right.Notes)
	}
	if right.Notes[0].Start != 0.5 {
		t.Fatalf("right note start = %v, want 0.5", right.Notes[0].Start)
	}
	// The absolute position is unchanged: 2 + 0.5 == the original 2.5.
	if right.Start+right.Notes[0].Start != 2.5 {
		t.Fatalf("note moved: absolute %v", right.Start+right.Notes[0].Start)
	}
	if len(tr.Clips) != 2 {
		t.Fatalf("clip count %d", len(tr.Clips))
	}
}

func TestSplitClipAudioAdvancesOffset(t *testing.T) {
	s := testSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	c, err := s.AddClip(tr.ID, 0, 8)
	if err != nil {
		t.Fatal(err)
	}
	c.Offset = 1
	right, err := s.SplitClip(tr.ID, c.ID, 3)
	if err != nil {
		t.Fatalf("split: %v", err)
	}
	if right.Offset != 4 {
		t.Fatalf("right offset = %v, want 4", right.Offset)
	}
	if c.Offset != 1 {
		t.Fatalf("left offset changed to %v", c.Offset)
	}
}

func TestSplitClipRejectsOutsideBeat(t *testing.T) {
	s := testSession(t)
	tr, c := midiClip(t, s)
	if _, err := s.SplitClip(tr.ID, c.ID, 4); err == nil {
		t.Fatal("split at the clip end should fail")
	}
	if _, err := s.SplitClip(tr.ID, c.ID, -1); err == nil {
		t.Fatal("split before the clip should fail")
	}
}

func TestDuplicateClipDoesNotShareNotes(t *testing.T) {
	s := testSession(t)
	tr, c := midiClip(t, s)
	if err := s.AddNote(tr.ID, c.ID, 60, 0.0, 1, 0.8); err != nil {
		t.Fatal(err)
	}
	dup, err := s.DuplicateClip(tr.ID, c.ID, 4)
	if err != nil {
		t.Fatal(err)
	}
	dup.Notes[0].Key = 72
	if c.Notes[0].Key != 60 {
		t.Fatalf("duplicate shares the note slice: original key became %d", c.Notes[0].Key)
	}
	if dup.ID == c.ID {
		t.Fatal("duplicate kept the source id")
	}
}

func TestMoveClipAcrossTracks(t *testing.T) {
	s := testSession(t)
	src, c := midiClip(t, s)
	dst := s.AddTrack("Pad", model.TrackMIDI, "")
	if err := s.MoveClip(src.ID, c.ID, dst.ID, 8); err != nil {
		t.Fatalf("move: %v", err)
	}
	if len(src.Clips) != 0 || len(dst.Clips) != 1 {
		t.Fatalf("clips: src=%d dst=%d", len(src.Clips), len(dst.Clips))
	}
	if dst.Clips[0].Start != 8 {
		t.Fatalf("start = %v", dst.Clips[0].Start)
	}
}

func TestMoveClipRejectsBus(t *testing.T) {
	s := testSession(t)
	_, c := midiClip(t, s)
	bus := s.AddTrack("Bus", model.TrackBus, "")
	if err := s.MoveClip(s.proj.Tracks[0].ID, c.ID, bus.ID, 0); err == nil {
		t.Fatal("a clip on a bus should fail")
	}
}

func TestNoteEditByIndex(t *testing.T) {
	s := testSession(t)
	tr, c := midiClip(t, s)
	if err := s.AddNote(tr.ID, c.ID, 60, 0, 1, 0.8); err != nil {
		t.Fatal(err)
	}
	if err := s.AddNote(tr.ID, c.ID, 64, 2, 1, 0.8); err != nil {
		t.Fatal(err)
	}
	key := 67
	start, length, vel := 1.0, 0.5, 0.4
	if err := s.SetNote(tr.ID, c.ID, 1, &key, &start, &length, &vel); err != nil {
		t.Fatalf("set note: %v", err)
	}
	notes := c.Notes
	if notes[1].Key != 67 || notes[1].Start != 1 || notes[1].Length != 0.5 || notes[1].Vel != 0.4 {
		t.Fatalf("note not updated: %+v", notes[1])
	}
	if err := s.DeleteNote(tr.ID, c.ID, 0); err != nil {
		t.Fatal(err)
	}
	if len(c.Notes) != 1 || c.Notes[0].Key != 67 {
		t.Fatalf("after delete: %+v", c.Notes)
	}
	if err := s.DeleteNote(tr.ID, c.ID, 5); err == nil {
		t.Fatal("out-of-range delete should fail")
	}
}

func TestSendValidation(t *testing.T) {
	s := testSession(t)
	tr, _ := midiClip(t, s)
	other := s.AddTrack("Other", model.TrackMIDI, "")
	bus := s.AddTrack("Verb", model.TrackBus, "")

	if err := s.AddSend(tr.ID, other.ID, 0.5, false); err == nil {
		t.Fatal("send to a non-bus should fail")
	}
	if err := s.AddSend(tr.ID, bus.ID, 0.5, false); err != nil {
		t.Fatalf("send to a bus: %v", err)
	}
	if err := s.AddSend(tr.ID, bus.ID, 0.5, false); err == nil {
		t.Fatal("duplicate send should fail")
	}
	if len(tr.Sends) != 1 || tr.Sends[0].Level != 0.5 {
		t.Fatalf("sends: %+v", tr.Sends)
	}
	level := 0.25
	if err := s.SetSend(tr.ID, 0, &level, nil); err != nil {
		t.Fatalf("set send: %v", err)
	}
	if tr.Sends[0].Level != 0.25 {
		t.Fatalf("level = %v", tr.Sends[0].Level)
	}
	if err := s.RemoveSend(tr.ID, 0); err != nil {
		t.Fatal(err)
	}
	if len(tr.Sends) != 0 {
		t.Fatalf("sends left: %d", len(tr.Sends))
	}
	if err := s.AddSend(bus.ID, other.ID, 0.5, false); err == nil {
		t.Fatal("a bus should not send")
	}
}

func TestSendRejectsParentBus(t *testing.T) {
	s := testSession(t)
	bus := s.AddTrack("Drum Bus", model.TrackBus, "")
	tr := s.AddTrack("Kick", model.TrackMIDI, "")
	tr.ParentID = bus.ID
	if err := s.AddSend(tr.ID, bus.ID, 0.5, false); err == nil {
		t.Fatal("send to the parent bus should fail: it would double the track")
	}
}

func TestAutomationReplacesSameBeat(t *testing.T) {
	s := testSession(t)
	tr, _ := midiClip(t, s)
	if err := s.SetAutomationPoint(tr.ID, "volume", 0, 0.8, 0); err != nil {
		t.Fatal(err)
	}
	if err := s.SetAutomationPoint(tr.ID, "volume", 0, 0.3, 0); err != nil {
		t.Fatal(err)
	}
	env := tr.Automation["volume"]
	if len(env.Points) != 1 || env.Points[0].Value != 0.3 {
		t.Fatalf("points: %+v", env.Points)
	}
	if err := s.SetAutomationPoint(tr.ID, "volume", 4, 1, 0); err != nil {
		t.Fatal(err)
	}
	if len(env.Points) != 2 {
		t.Fatalf("points: %d", len(env.Points))
	}
	if err := s.RemoveAutomationPoint(tr.ID, "volume", 3.9); err != nil {
		t.Fatalf("remove nearest: %v", err)
	}
	if len(env.Points) != 1 {
		t.Fatalf("points after remove: %d", len(env.Points))
	}
	if err := s.ClearAutomation(tr.ID, "volume"); err != nil {
		t.Fatal(err)
	}
	if _, ok := tr.Automation["volume"]; ok {
		t.Fatal("envelope survived clear")
	}
}

func TestTimeSigValidation(t *testing.T) {
	s := testSession(t)
	if err := s.SetTimeSig(7, 8); err != nil {
		t.Fatalf("7/8: %v", err)
	}
	if s.proj.TimeSigNum != 7 || s.proj.TimeSigDen != 8 {
		t.Fatalf("meter = %d/%d", s.proj.TimeSigNum, s.proj.TimeSigDen)
	}
	if err := s.SetTimeSig(4, 5); err == nil {
		t.Fatal("denominator 5 should fail")
	}
	if err := s.SetTimeSig(0, 4); err == nil {
		t.Fatal("numerator 0 should fail")
	}
}

func TestDuplicateTrackIsDeep(t *testing.T) {
	s := testSession(t)
	tr, c := midiClip(t, s)
	if err := s.AddNote(tr.ID, c.ID, 60, 0, 1, 0.8); err != nil {
		t.Fatal(err)
	}
	if err := s.AddSend(tr.ID, s.AddTrack("Verb", model.TrackBus, "").ID, 0.3, false); err != nil {
		t.Fatal(err)
	}
	dup, err := s.DuplicateTrack(tr.ID)
	if err != nil {
		t.Fatalf("duplicate track: %v", err)
	}
	if dup.ID == tr.ID {
		t.Fatal("duplicate kept the id")
	}
	if len(dup.Clips) != 1 || len(dup.Sends) != 1 {
		t.Fatalf("copy lost parts: clips=%d sends=%d", len(dup.Clips), len(dup.Sends))
	}
	dup.Clips[0].Notes[0].Key = 72
	if tr.Clips[0].Notes[0].Key != 60 {
		t.Fatal("duplicate shares clip state with the source")
	}
	dup.Sends[0].Level = 0.9
	if tr.Sends[0].Level == 0.9 {
		t.Fatal("duplicate shares the sends slice")
	}
}

func TestMoveTrackOrder(t *testing.T) {
	s := testSession(t)
	a := s.AddTrack("A", model.TrackMIDI, "")
	b := s.AddTrack("B", model.TrackMIDI, "")
	c := s.AddTrack("C", model.TrackMIDI, "")
	pos := func(id string) int {
		for i, tr := range s.proj.Tracks {
			if tr.ID == id {
				return i
			}
		}
		return -1
	}
	if err := s.MoveTrack(c.ID, 0); err != nil {
		t.Fatal(err)
	}
	// The starter project already has tracks, so compare positions, not the
	// first three slots.
	if pos(c.ID) != 0 {
		t.Fatalf("C is at %d, want 0", pos(c.ID))
	}
	if pos(b.ID) != pos(a.ID)+1 {
		t.Fatalf("order broke: A=%d B=%d", pos(a.ID), pos(b.ID))
	}
	// Out-of-range means "end", not an error.
	if err := s.MoveTrack(a.ID, 99); err != nil {
		t.Fatal(err)
	}
	if pos(a.ID) != len(s.proj.Tracks)-1 {
		t.Fatalf("A is at %d, want the end", pos(a.ID))
	}
}

func TestTrackFlagAndMix(t *testing.T) {
	s := testSession(t)
	tr, _ := midiClip(t, s)
	if err := s.SetTrackFlag(tr.ID, "mute", true); err != nil {
		t.Fatal(err)
	}
	if !tr.Mute {
		t.Fatal("mute not set")
	}
	if err := s.SetTrackFlag(tr.ID, "solo", true); err != nil {
		t.Fatal(err)
	}
	if !tr.Solo {
		t.Fatal("solo not set")
	}
	if err := s.SetTrackFlag(tr.ID, "nope", true); err == nil {
		t.Fatal("unknown flag should fail")
	}
	vol, pan := 0.6, -0.5
	if err := s.SetTrackMix(tr.ID, &vol, &pan, nil); err != nil {
		t.Fatal(err)
	}
	if tr.Volume != 0.6 || tr.Pan != -0.5 {
		t.Fatalf("mix = %v/%v", tr.Volume, tr.Pan)
	}
	bad := 2.0
	if err := s.SetTrackMix(tr.ID, nil, &bad, nil); err == nil {
		t.Fatal("pan outside -1..1 should fail")
	}
}

func TestFXParamAndBypass(t *testing.T) {
	s := testSession(t)
	tr, _ := midiClip(t, s)
	if err := s.AddFX(tr.ID, "wisp.eq"); err != nil {
		t.Fatalf("add fx: %v", err)
	}
	if err := s.SetFXParam(tr.ID, 0, "lowGain", 3.5); err != nil {
		t.Fatalf("set param: %v", err)
	}
	if got := tr.FX[0].Params["lowGain"]; got != 3.5 {
		t.Fatalf("param = %v", got)
	}
	if err := s.SetFXMix(tr.ID, 0, 0.5); err != nil {
		t.Fatal(err)
	}
	if tr.FX[0].Mix != 0.5 {
		t.Fatalf("mix = %v", tr.FX[0].Mix)
	}
	if err := s.SetFXBypass(tr.ID, 0, true); err != nil {
		t.Fatal(err)
	}
	if !tr.FX[0].Bypass {
		t.Fatal("bypass not set")
	}
	if err := s.SetFXParam(tr.ID, 9, "x", 1); err == nil {
		t.Fatal("out-of-range index should fail")
	}
}

func TestInstrumentSwitchResetsParams(t *testing.T) {
	s := testSession(t)
	tr := s.AddTrack("Keys", model.TrackMIDI, "")
	tr.Instrument.Params["cutoff"] = 0.9
	if err := s.SetInstrument(tr.ID, "wisp.drums", nil); err != nil {
		t.Fatalf("switch: %v", err)
	}
	if tr.Instrument.Plugin != "wisp.drums" {
		t.Fatalf("plugin = %s", tr.Instrument.Plugin)
	}
	if _, leaked := tr.Instrument.Params["cutoff"]; leaked {
		t.Fatal("a parameter leaked across an instrument change")
	}
	if err := s.SetInstrument(tr.ID, "no.such", nil); err == nil {
		t.Fatal("unknown instrument should fail")
	}
}

// A bounce must leave an audio clip that reads back, and the undo entry must be
// the way back to the notes: that is the whole contract.
func TestBounceClipFreezesToAudio(t *testing.T) {
	s := testSession(t)
	s.path = filepath.Join(t.TempDir(), "song.wisp")
	tr, c := midiClip(t, s)
	if err := s.AddNote(tr.ID, c.ID, 60, 0.5, 1, 0.9); err != nil {
		t.Fatal(err)
	}
	out, err := s.BounceClip(tr.ID, c.ID)
	if err != nil {
		t.Fatalf("bounce: %v", err)
	}
	if out.Kind != model.ClipAudio {
		t.Fatalf("kind = %s", out.Kind)
	}
	if out.Audio == nil || out.Audio.Frames == 0 {
		t.Fatalf("no audio attached: %+v", out.Audio)
	}
	if _, err := os.Stat(out.Audio.Path); err != nil {
		t.Fatalf("bounced file missing: %v", err)
	}
	if out.Start != c.Start || out.Length != c.Length {
		t.Fatalf("bounce moved the clip: %v/%v", out.Start, out.Length)
	}
	if len(tr.Clips) != 1 {
		t.Fatalf("clips on track = %d", len(tr.Clips))
	}
	if !s.Undo() {
		t.Fatal("no undo entry")
	}
	after := s.Project().Track(tr.ID)
	if after == nil || len(after.Clips) != 1 || after.Clips[0].Kind != model.ClipMIDI {
		t.Fatalf("undo did not restore the midi clip: %+v", after)
	}
	if len(after.Clips[0].Notes) != 1 {
		t.Fatalf("undo lost the notes: %+v", after.Clips[0].Notes)
	}
}

func TestBounceRejectsAudioClip(t *testing.T) {
	s := testSession(t)
	s.path = filepath.Join(t.TempDir(), "song.wisp")
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	c, err := s.AddClip(tr.ID, 0, 4)
	if err != nil {
		t.Fatal(err)
	}
	c.Kind = model.ClipAudio
	if _, err := s.BounceClip(tr.ID, c.ID); err == nil {
		t.Fatal("bouncing audio should fail")
	}
}
