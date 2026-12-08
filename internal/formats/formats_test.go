package formats

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"

	"github.com/neko233-com/wisp/internal/model"
)

const sampleRPP = `<REAPER_PROJECT 0.1 "7.19/win64" 1700000000
  TEMPO 128 4 4
  <TRACK
    NAME "Drums"
    VOLPAN 0.800000 0.000000 1 -1 1
    MUTESOLO 0 1 0
    <ITEM
      POSITION 0
      LENGTH 8
      NAME "Beat"
      <SOURCE MIDI
        HASDATA 1 960 QN
        E 0 90 24 64
        E 960 80 24 00
        E 480 90 26 50
        E 960 80 26 00
      >
    >
  >
  <TRACK
    NAME "Keys"
    VOLPAN 0.500000 0.200000 1 -1 1
    MUTESOLO 1 0 0
    <ITEM
      POSITION 4
      LENGTH 4
      NAME "Chord"
      <SOURCE MIDI
        HASDATA 1 960 QN
        E 3840 90 3c 60
        E 4800 80 3c 00
      >
    >
  >
>
`

func TestImportRPP(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "song.rpp")
	if err := os.WriteFile(path, []byte(sampleRPP), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := ImportRPP(path)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if p.BPM != 128 {
		t.Fatalf("bpm = %v, want 128", p.BPM)
	}
	if len(p.Tracks) != 2 {
		t.Fatalf("tracks = %d, want 2", len(p.Tracks))
	}
	if p.Tracks[0].Name != "Drums" || !p.Tracks[0].Solo {
		t.Fatalf("track 0 = %+v", p.Tracks[0])
	}
	if !p.Tracks[1].Mute || p.Tracks[1].Pan < 0.1 {
		t.Fatalf("track 1 mute/pan = %v %v", p.Tracks[1].Mute, p.Tracks[1].Pan)
	}
	notes := p.Tracks[0].Clips[0].Notes
	if len(notes) != 2 {
		t.Fatalf("notes = %d, want 2", len(notes))
	}
	if notes[0].Key != 36 || notes[0].Start != 0 || notes[0].Length != 1 {
		t.Fatalf("note 0 = %+v", notes[0])
	}
	if got := p.Tracks[1].Clips[0]; got.Start != 4 || len(got.Notes) != 1 || got.Notes[0].Start != 0 {
		t.Fatalf("second clip = %+v start %v note %+v", got, got.Start, got.Notes)
	}
}

func TestRPPRoundTrip(t *testing.T) {
	p := model.NewProject("Round")
	p.BPM = 96
	track := &model.Track{
		ID: model.NewID("trk"), Name: "Bass \"low\"", Kind: model.TrackMIDI,
		Volume: 0.77, Pan: -0.3, Height: 84,
		Instrument: model.Instrument{Plugin: "wisp.synth"}, Automation: map[string]*model.Envelope{},
	}
	track.Clips = []*model.Clip{{
		ID: model.NewID("clp"), Name: "Line", Kind: model.ClipMIDI,
		Start: 2, Length: 8, Gain: 1,
		Notes: []model.Note{{Start: 0, Length: 0.5, Key: 40, Vel: 0.8}, {Start: 2, Length: 1, Key: 43, Vel: 0.7}},
	}}
	p.Tracks = []*model.Track{track}

	dir := t.TempDir()
	path := filepath.Join(dir, "round.rpp")
	if err := ExportRPP(p, path); err != nil {
		t.Fatalf("export: %v", err)
	}
	back, err := ImportRPP(path)
	if err != nil {
		t.Fatalf("reimport: %v", err)
	}
	if back.BPM != 96 || len(back.Tracks) != 1 {
		t.Fatalf("bpm/tracks = %v/%d", back.BPM, len(back.Tracks))
	}
	got := back.Tracks[0]
	if got.Name != "Bass 'low'" {
		t.Fatalf("name = %q", got.Name)
	}
	if len(got.Clips) != 1 || len(got.Clips[0].Notes) != 2 {
		t.Fatalf("clips = %+v", got.Clips)
	}
	if got.Clips[0].Start != 2 || got.Clips[0].Notes[1].Key != 43 {
		t.Fatalf("clip = %+v", got.Clips[0])
	}
}

func TestSMFRoundTrip(t *testing.T) {
	p := model.NewProject("Midi")
	p.BPM = 140
	tr := &model.Track{ID: model.NewID("trk"), Name: "Lead", Kind: model.TrackMIDI,
		Volume: 0.8, Instrument: model.Instrument{Plugin: "wisp.synth"}, Automation: map[string]*model.Envelope{}}
	tr.Clips = []*model.Clip{{
		ID: model.NewID("clp"), Kind: model.ClipMIDI, Start: 0, Length: 4, Gain: 1,
		Notes: []model.Note{
			{Start: 0, Length: 1, Key: 60, Vel: 0.9},
			{Start: 1.5, Length: 0.5, Key: 64, Vel: 0.6},
			{Start: 2, Length: 2, Key: 67, Vel: 1},
		},
	}}
	p.Tracks = []*model.Track{tr}

	dir := t.TempDir()
	path := filepath.Join(dir, "lead.mid")
	if err := ExportSMF(p, path); err != nil {
		t.Fatalf("export: %v", err)
	}
	back, err := ImportSMF(path)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(back.Tracks) != 1 {
		t.Fatalf("tracks = %d", len(back.Tracks))
	}
	notes := back.Tracks[0].Clips[0].Notes
	if len(notes) != 3 {
		t.Fatalf("notes = %d: %+v", len(notes), notes)
	}
	if notes[0].Key != 60 || notes[1].Start != 1.5 || notes[2].Length != 2 {
		t.Fatalf("notes = %+v", notes)
	}
	if back.BPM < 139 || back.BPM > 141 {
		t.Fatalf("bpm = %v", back.BPM)
	}
}

const sampleALS = `<Ableton MajorVersion="5" MinorVersion="11.0_11300" SchemaChangeCount="3" Creator="Ableton Live 11.3">
<LiveSet><Tracks>
  <MidiTrack Id="1">
    <Name><EffectiveName Value="Bass"/></Name>
    <DeviceChain><MainSequencer><ClipSlotList>
      <ClipSlot><ClipSlot><Value>
        <MidiClip Time="0" CurrentEnd="8">
          <Name Value="Riff"/>
          <KeyTracks><KeyTrack>
            <MidiKey Value="36"/>
            <Notes>
              <MidiNoteEvent Time="0" Duration="0.5" Velocity="100"/>
              <MidiNoteEvent Time="1" Duration="0.25" Velocity="80"/>
            </Notes>
          </KeyTrack></KeyTracks>
        </MidiClip>
      </Value></ClipSlot></ClipSlot>
    </ClipSlotList></MainSequencer></DeviceChain>
  </MidiTrack>
  <AudioTrack Id="2">
    <Name><EffectiveName Value="Vox"/></Name>
    <DeviceChain><MainSequencer><ClipSlotList>
      <ClipSlot><ClipSlot><Value>
        <AudioClip Time="4" CurrentEnd="8">
          <SampleRef><FileRef><Path Value="Samples/vox.wav"/></FileRef></SampleRef>
        </AudioClip>
      </Value></ClipSlot></ClipSlot>
    </ClipSlotList></MainSequencer></DeviceChain>
  </AudioTrack>
</Tracks>
<Tempo><Manual Value="126"/></Tempo>
</LiveSet></Ableton>`

func TestImportALS(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "set.als")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(f)
	if _, err := zw.Write([]byte(sampleALS)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()

	p, err := ImportALS(path)
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if p.BPM != 126 {
		t.Fatalf("bpm = %v", p.BPM)
	}
	if len(p.Tracks) != 2 {
		t.Fatalf("tracks = %d", len(p.Tracks))
	}
	if p.Tracks[0].Name != "Bass" || len(p.Tracks[0].Clips[0].Notes) != 2 {
		t.Fatalf("track 0 = %+v", p.Tracks[0])
	}
	n := p.Tracks[0].Clips[0].Notes[1]
	if n.Start != 1 || n.Length != 0.25 || n.Key != 36 {
		t.Fatalf("note = %+v", n)
	}
	audio := p.Tracks[1]
	if audio.Kind != model.TrackAudio || audio.Clips[0].Audio == nil {
		t.Fatalf("audio track = %+v", audio)
	}
	if filepath.Base(audio.Clips[0].Audio.Path) != "vox.wav" {
		t.Fatalf("audio path = %q", audio.Clips[0].Audio.Path)
	}
	if audio.Clips[0].Start != 4 {
		t.Fatalf("audio clip start = %v", audio.Clips[0].Start)
	}
}

func TestUnsupported(t *testing.T) {
	if _, err := Import("x.mp3"); err == nil {
		t.Fatal("expected error for mp3")
	}
	p := model.NewProject("x")
	if err := Export(p, "x.als"); err == nil {
		t.Fatal("expected als export refusal")
	}
}
