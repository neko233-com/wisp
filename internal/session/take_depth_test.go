package session

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/plugins"
)

// TestCountInDropsFramesBeforeThePlayhead is the count-in contract: the click
// rolls first, the take still starts on the playhead, and every frame captured
// before it is dropped instead of shifting the whole performance late.
func TestCountInDropsFramesBeforeThePlayhead(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Engine().Seek(8)

	// 48 kHz at 120 BPM is 24000 frames per beat. One bar of 4/4 is 4 beats of
	// count-in, i.e. 96000 frames that must not reach the file.
	const blockFrames = 40000
	blocks := make([][]float32, 3)
	for i := range blocks {
		blocks[i] = make([]float32, blockFrames*2)
	}
	s.openInput = func(id, sr int) (audio.Input, error) {
		return &fakeInput{sr: sr, chunks: blocks}, nil
	}
	if _, err := s.RecordStartWith(1); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if got := s.Engine().Beat(); got != 4 {
		t.Errorf("transport starts at beat %.2f, want 4 (one bar back)", got)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if len(tr.Clips) != 1 {
		t.Fatalf("clips: %d", len(tr.Clips))
	}
	c := tr.Clips[0]
	if c.Start != 8 {
		t.Errorf("clip starts at %.2f, want the playhead 8", c.Start)
	}
	src, err := audio.ReadWAV(c.Audio.Path)
	if err != nil {
		t.Fatalf("read take: %v", err)
	}
	want := int64(blockFrames*3) - 96000
	if src.Frames != want {
		t.Errorf("take has %d frames, want %d after the count-in trim", src.Frames, want)
	}
	if got := c.Length; got < 0.9 || got > 1.1 {
		t.Errorf("clip length %.2f beats, want ~1", got)
	}
}

// TestCountInNotesAreOnlyMonitored: a key pressed during the count-in is heard
// but does not enter the take, and one pressed after it lands relative to the
// playhead, not the count-in.
func TestCountInNotesAreOnlyMonitored(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Keys", model.TrackMIDI, "")
	tr.Arm = true
	s.Engine().Seek(8)
	if _, err := s.RecordStartWith(1); err != nil {
		t.Fatalf("record start: %v", err)
	}
	// Beat 4: still counting in.
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x90, Data1: 60, Data2: 100}); err != nil {
		t.Fatal(err)
	}
	s.Engine().Seek(5)
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x80, Data1: 60, Data2: 0}); err != nil {
		t.Fatal(err)
	}
	// Beat 9: the take is running.
	s.Engine().Seek(9)
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x90, Data1: 64, Data2: 100}); err != nil {
		t.Fatal(err)
	}
	s.Engine().Seek(10)
	if err := s.FeedMIDI(audio.MIDIEvent{Status: 0x80, Data1: 64, Data2: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if len(tr.Clips) != 1 {
		t.Fatalf("clips: %d", len(tr.Clips))
	}
	notes := tr.Clips[0].Notes
	if len(notes) != 1 {
		t.Fatalf("notes: %+v, want only the one played after the count-in", notes)
	}
	n := notes[0]
	if n.Key != 64 || n.Start != 1 || n.Length != 1 {
		t.Errorf("note = %+v, want key 64 start 1 length 1", n)
	}
}

// TestRememberedDeviceFallsBackWhenItIsGone: devices.json outlives a USB cable.
// A missing endpoint must not fail the take.
func TestRememberedDeviceFallsBackWhenItIsGone(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.dev = DeviceSettings{Audio: 99, MIDI: -1}
	got := -2
	s.openInput = func(id, sr int) (audio.Input, error) {
		got = id
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, 480*2)}}, nil
	}
	if _, err := s.RecordStart(); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if got != -1 {
		t.Errorf("opened device %d, want the default (-1)", got)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if len(tr.Clips) != 1 {
		t.Fatalf("clips: %d", len(tr.Clips))
	}
}

// TestMonitorIsOffAfterTheTake: monitoring is a take-time choice. Leaving it on
// after the button is released is a feedback loop with a delay.
func TestMonitorIsOffAfterTheTake(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.dev = DeviceSettings{Audio: -1, MIDI: -1, Monitor: true}
	s.openInput = func(id, sr int) (audio.Input, error) {
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, 480*2)}}, nil
	}
	if _, err := s.RecordStart(); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if !s.Engine().Monitoring() {
		t.Fatal("monitoring did not follow the setting")
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if s.Engine().Monitoring() {
		t.Fatal("monitoring survived the take")
	}
	if s.Devices().Monitor {
		t.Error("devices.json still says monitor on")
	}
	// The setting is written where the test pointed it, not the machine.
	data, err := os.ReadFile(s.devPath)
	if err != nil {
		t.Fatalf("devices file: %v", err)
	}
	if strings.Contains(string(data), `"monitor": true`) {
		t.Errorf("devices file still says monitor on:\n%s", data)
	}
}

// TestLatencyPullsTheTakeBackWithoutChangingLength: an interface that reports
// 20 ms puts the performance 20 ms before the playhead, because that is where it
// was played. The length is the device's business, not the offset's.
func TestLatencyPullsTheTakeBackWithoutChangingLength(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Engine().Seek(8)
	s.dev = DeviceSettings{Audio: -1, MIDI: -1, LatencyMs: 20}
	s.openInput = func(id, sr int) (audio.Input, error) {
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, 4800*2)}}, nil
	}
	if _, err := s.RecordStart(); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	c := tr.Clips[0]
	// 20 ms at 120 BPM is 0.04 beats.
	if math.Abs(c.Start-7.96) > 0.001 {
		t.Errorf("clip starts at %.4f, want 7.96", c.Start)
	}
	if c.Length < 0.15 || c.Length > 0.25 {
		t.Errorf("latency changed the length: %.3f beats", c.Length)
	}
}

// TestZeroLatencyLandsOnThePlayhead is the other half: the default must not
// move a take at all.
func TestZeroLatencyLandsOnThePlayhead(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Engine().Seek(8)
	s.openInput = func(id, sr int) (audio.Input, error) {
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, 480*2)}}, nil
	}
	if _, err := s.RecordStart(); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if got := tr.Clips[0].Start; got != 8 {
		t.Errorf("clip starts at %.4f, want exactly 8", got)
	}
}

// TestTakeOverrideDoesNotTouchTheSetting: a one-off device on the command line
// is for that take; devices.json keeps the remembered endpoint.
func TestTakeOverrideDoesNotTouchTheSetting(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.dev = DeviceSettings{Audio: 5, MIDI: -1}
	got := -2
	s.openInput = func(id, sr int) (audio.Input, error) {
		got = id
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, 480*2)}}, nil
	}
	if _, err := s.RecordStartOpts(RecordOptions{CountIn: -1, Audio: intp(-1)}); err != nil {
		t.Fatalf("record start: %v", err)
	}
	if got != -1 {
		t.Errorf("opened device %d, want the override -1", got)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if s.Devices().Audio != 5 {
		t.Errorf("the override leaked into devices.json: audio=%d", s.Devices().Audio)
	}
}

func intp(v int) *int { return &v }

// TestCountInCountdownRunsDown: the window shows remaining beats, and the value
// is zero exactly when the take starts.
func TestCountInCountdownRunsDown(t *testing.T) {
	s := recordSession(t)
	tr := s.AddTrack("Vox", model.TrackAudio, "")
	tr.Arm = true
	s.Engine().Seek(8)
	s.openInput = func(id, sr int) (audio.Input, error) {
		// More than one bar of 4/4 at 48 kHz/120 BPM (96000 frames), so the
		// count-in trim leaves a real take behind.
		return &fakeInput{sr: sr, chunks: [][]float32{make([]float32, 100000*2)}}, nil
	}
	if _, err := s.RecordStartWith(1); err != nil {
		t.Fatalf("record start: %v", err)
	}
	left, total := s.CountIn()
	if left != 4 || total != 4 {
		t.Errorf("count-in = %d/%d, want 4/4", left, total)
	}
	s.Engine().Seek(6)
	if left, _ := s.CountIn(); left != 2 {
		t.Errorf("count-in at beat 6 reads %d, want 2", left)
	}
	s.Engine().Seek(8)
	if left, _ := s.CountIn(); left != 0 {
		t.Errorf("count-in at the playhead reads %d, want 0", left)
	}
	if _, err := s.RecordStop(); err != nil {
		t.Fatalf("record stop: %v", err)
	}
	if left, total := s.CountIn(); left != 0 || total != 0 {
		t.Errorf("count-in after the take = %d/%d, want 0/0", left, total)
	}
}

// TestNewAppliesTheSavedMonitor: state's input.monitor must agree with the
// switch the user left on, or an agent reads a lie.
func TestNewAppliesTheSavedMonitor(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("AppData", dir)
	if err := os.MkdirAll(filepath.Join(dir, "Wisp"), 0o755); err != nil {
		t.Fatal(err)
	}
	blob := `{"audio":-1,"midi":-1,"monitor":true,"countIn":2}`
	if err := os.WriteFile(filepath.Join(dir, "Wisp", "devices.json"), []byte(blob), 0o644); err != nil {
		t.Fatal(err)
	}
	s := New(plugins.NewRegistry())
	if !s.Engine().Monitoring() {
		t.Fatal("the saved monitor did not reach the engine")
	}
	if s.Devices().CountIn != 2 {
		t.Errorf("count-in = %d, want 2", s.Devices().CountIn)
	}
}

// TestDevicesCommandPersists: input.use is the window's picker and the agent's
// call, so it must round-trip through the same file.
func TestDevicesCommandPersists(t *testing.T) {
	s := recordSession(t)
	if _, err := s.ExecLocal("input.use", map[string]any{
		"audio": 1, "midi": 0, "monitor": true, "countin": 2}); err != nil {
		t.Fatalf("input.use: %v", err)
	}
	d := s.Devices()
	if d.Audio != 1 || d.MIDI != 0 || !d.Monitor || d.CountIn != 2 {
		t.Fatalf("devices = %+v", d)
	}
	if !s.Engine().Monitoring() {
		t.Error("input.use did not reach the engine")
	}
	if _, err := s.ExecLocal("monitor", map[string]any{"on": false}); err != nil {
		t.Fatalf("monitor: %v", err)
	}
	if s.Devices().Monitor || s.Engine().Monitoring() {
		t.Error("monitor off did not stick")
	}
}
