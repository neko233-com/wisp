package session

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/neko233-com/wisp/internal/audio"
	"github.com/neko233-com/wisp/internal/model"
)

// Recording is a take in progress. Its anchor is the playhead: every event is
// converted to a project beat when it arrives, so a tempo change mid-take moves
// the events with the bar grid instead of drifting against the wall clock.
type recording struct {
	mu        sync.Mutex
	track     string
	kind      model.TrackKind
	startBeat float64
	// skip is how many stereo frames were captured before the playhead, during
	// a count-in. They are dropped as they arrive so the take's first sample is
	// the one under the playhead.
	skip int64
	// countInBeats is the whole count-in, for the window's countdown.
	countInBeats float64
	// latencyBeats shifts the landed clip earlier by the interface's input
	// delay, so the performance sits where it was played.
	latencyBeats float64
	// keep caps the frames this pass accepts (punch out); zero means unbounded.
	keep int64
	// roundStart is the beat the pass in flight began at; it moves to the loop
	// start after every wrap.
	roundStart float64
	passes     int
	undoPushed bool
	punchEnd   float64
	quit       chan struct{}
	watchDone  chan struct{}
	in        audio.Input
	midi      audio.MIDIInput
	chunks    []float32
	open      map[int]float64 // key -> note-on beat
	notes     []model.Note
	clip      string // target MIDI clip, resolved at start
	done      chan struct{}
	stopped   bool
}

// Recording reports whether a take is running.
func (s *Session) Recording() bool {
	s.recMu.Lock()
	defer s.recMu.Unlock()
	return s.rec != nil
}

// RecordOptions is one take's deviations from the machine settings. Zero values
// mean "use what devices.json says", so a caller that only wants a count-in
// stays a one-liner.
type RecordOptions struct {
	CountIn int  // bars; -1 uses the machine setting
	Audio   *int // capture endpoint override, nil uses the machine setting
	MIDI    *int // MIDI port override, nil uses the machine setting
	// From and To punch a beat range into the take; nil means unbounded.
	From *float64
	To   *float64
}

// RecordStart arms capture on the armed track using the machine's count-in
// setting. See RecordStartWith.
func (s *Session) RecordStart() (string, error) { return s.RecordStartWith(-1) }

// RecordStartWith arms capture with a count-in of countIn bars (negative uses
// the machine setting). See RecordStartOpts.
func (s *Session) RecordStartWith(countIn int) (string, error) {
	return s.RecordStartOpts(RecordOptions{CountIn: countIn})
}

// RecordStartOpts arms capture on the armed track. An audio track opens the
// selected capture device; a MIDI track opens the selected MIDI port when one
// exists and, when the machine has none, still records whatever `midi.feed`
// sends. The transport is started from wherever the playhead is, because a take
// that does not move is a still image of silence.
//
// The click rolls from startBeat-countIn*num, but the take still begins at the
// playhead: frames captured before it are dropped. Input latency shifts the take
// earlier so the performance lands where it was played; it never changes length.
func (s *Session) RecordStartOpts(o RecordOptions) (string, error) {
	s.recMu.Lock()
	if s.rec != nil {
		s.recMu.Unlock()
		return "", errors.New("wisp: already recording")
	}
	dev := s.dev
	s.recMu.Unlock()

	t := s.recordTarget()
	if t == nil {
		return "", errors.New("wisp: arm a track first (track.flag <track> arm on)")
	}
	countIn := o.CountIn
	if countIn < 0 {
		countIn = dev.CountIn
	}
	if countIn > 4 {
		countIn = 4
	}
	audioID, midiID := dev.Audio, dev.MIDI
	if o.Audio != nil {
		audioID = *o.Audio
	}
	if o.MIDI != nil {
		midiID = *o.MIDI
	}
	rec := &recording{track: t.ID, kind: t.Kind, open: map[int]float64{},
		done: make(chan struct{}), quit: make(chan struct{}), watchDone: make(chan struct{})}
	startBeat := s.engine.Beat()
	rec.startBeat = startBeat
	rec.roundStart = startBeat
	rec.countInBeats = float64(countIn) * float64(s.timeSigNum())
	spb := float64(s.proj.SampleRate) * 60 / math.Max(s.proj.BPM, 1)
	// Punch: the kept window is [from, to]. Frames before it are dropped on
	// arrival, frames after it are refused, so the file never holds a trim. It is
	// validated before the transport moves, so a bad range leaves it where it was.
	if o.From != nil {
		from := math.Max(*o.From, startBeat)
		rec.roundStart = from
		rec.skip += int64(math.Round((from - startBeat) * spb))
	}
	if o.To != nil {
		to := *o.To
		if to <= rec.roundStart {
			s.Logf("error", "punch range %.3f–%.3f does not overlap the take at %.3f", rec.roundStart, to, startBeat)
			return "", fmt.Errorf("wisp: punch range ends before the take starts (%.3f ≤ %.3f)", to, rec.roundStart)
		}
		rec.punchEnd = to
		rec.keep = int64(math.Round((to - rec.roundStart) * spb))
	}
	// The count-in rolls the transport back before the take; both track kinds
	// start from the same place, so the click grid is the same for a mic and a
	// keyboard.
	if countIn > 0 {
		from := math.Max(0, startBeat-rec.countInBeats)
		rec.skip += int64(math.Round((startBeat - from) * spb))
		s.engine.Seek(from)
	}
	// Only capture has a buffer between the room and the file: a MIDI port is
	// already where the key was pressed.
	rec.latencyBeats = 0
	if t.Kind == model.TrackAudio {
		rec.latencyBeats = float64(dev.LatencyMs) / 1000 * s.proj.BPM / 60
		in, err := s.inputDevice(s.resolveInputID(audioID), s.proj.SampleRate)
		if err != nil {
			return "", err
		}
		rec.in = in
		s.engine.Monitor(dev.Monitor)
		go s.pumpInput(rec)
		go s.watchLoop(rec)
	} else {
		rec.clip = s.clipAt(t, startBeat)
		if in, err := s.midiDevice(s.resolveMIDIID(midiID), func(ev audio.MIDIEvent) { s.midiEvent(rec, ev) }); err == nil {
			rec.midi = in
		} else {
			s.Logf("system", "MIDI input: %v — recording from midi.feed only", err)
		}
	}

	s.recMu.Lock()
	s.rec = rec
	s.recMu.Unlock()

	if !s.engine.Playing() {
		s.Play()
	}
	s.SetNotice("Recording on " + t.Name)
	s.Logf("agent", "Record start on %s at beat %.2f (count-in %d, latency %d ms)", t.Name, rec.startBeat, countIn, dev.LatencyMs)
	return fmt.Sprintf("recording %s from beat %.2f", t.Name, rec.startBeat), nil
}

func (s *Session) timeSigNum() int {
	if s.proj.TimeSigNum > 0 {
		return s.proj.TimeSigNum
	}
	return 4
}

// ArmedRecordOptions is what the window's record button sends: the machine's
// count-in, and a punch to the loop range when that switch is on. It lives in the
// session so the window, the bridge and `wisp exec` share one definition of
// "record what the transport is set to".
func (s *Session) ArmedRecordOptions() RecordOptions {
	o := RecordOptions{CountIn: -1}
	s.recMu.Lock()
	punch := s.punchToLoop
	s.recMu.Unlock()
	if !punch || !s.proj.Loop.Enabled {
		return o
	}
	from, to := s.proj.Loop.Start, s.proj.Loop.End
	o.From, o.To = &from, &to
	return o
}

// SetPunchToLoop makes the record button punch to the loop range.
func (s *Session) SetPunchToLoop(on bool) {
	s.recMu.Lock()
	s.punchToLoop = on
	s.recMu.Unlock()
}

// PunchToLoop reports whether the record button punches to the loop range.
func (s *Session) PunchToLoop() bool {
	s.recMu.Lock()
	defer s.recMu.Unlock()
	return s.punchToLoop
}

// CountIn reports how many beats of count-in remain and how many the count-in
// has in total. Both read zero when no take is counting in.
func (s *Session) CountIn() (left, total int) {
	s.recMu.Lock()
	rec := s.rec
	s.recMu.Unlock()
	if rec == nil || rec.countInBeats <= 0 {
		return 0, 0
	}
	beat := s.engine.Beat()
	if beat >= rec.startBeat {
		return 0, int(rec.countInBeats)
	}
	left = int(math.Ceil(rec.startBeat - beat))
	if left < 0 {
		left = 0
	}
	return left, int(rec.countInBeats)
}

// recordTarget returns the armed track, creating an audio track when nothing is
// armed. Recording should not fail because the user forgot a flag.
func (s *Session) recordTarget() *model.Track {
	for _, t := range s.proj.Tracks {
		if t.Arm && t.Kind != model.TrackBus {
			return t
		}
	}
	t := s.AddTrack("Take", model.TrackAudio, "")
	t.Arm = true
	s.Touch()
	return t
}

func (s *Session) clipAt(t *model.Track, beat float64) string {
	for _, c := range t.Clips {
		if c.Start <= beat && c.End() > beat {
			return c.ID
		}
	}
	return ""
}

func (s *Session) pumpInput(rec *recording) {
	defer close(rec.done)
	for {
		block, err := rec.in.Read()
		if err != nil {
			return
		}
		// Monitoring hears the whole block, count-in included: a player waiting
		// for the downbeat still wants to hear their instrument.
		s.engine.PushMonitor(block)
		rec.mu.Lock()
		if rec.skip > 0 {
			frames := int64(len(block) / 2)
			if rec.skip >= frames {
				rec.skip -= frames
				rec.mu.Unlock()
				continue
			}
			block = block[rec.skip*2:]
			rec.skip = 0
		}
		// A punch-out is a hard stop on the file, not a trim afterwards.
		if rec.keep > 0 {
			room := rec.keep - int64(len(rec.chunks)/2)
			if room <= 0 {
				rec.mu.Unlock()
				continue
			}
			if int64(len(block)/2) > room {
				block = block[:room*2]
			}
		}
		rec.chunks = append(rec.chunks, block...)
		rec.mu.Unlock()
	}
}

// midiEvent is the device callback (or midi.feed). It must not block: it only
// appends and asks the engine to monitor. Notes from the count-in are heard but
// not written: the take starts at the playhead.
func (s *Session) midiEvent(rec *recording, ev audio.MIDIEvent) {
	switch {
	case ev.NoteOn():
		beat := s.engine.Beat()
		s.engine.LiveNote(rec.track, int(ev.Data1), float64(ev.Data2)/127, false)
		if beat < rec.startBeat-1e-9 {
			return
		}
		rec.mu.Lock()
		rec.open[int(ev.Data1)] = math.Max(beat, rec.startBeat)
		rec.mu.Unlock()
	case ev.NoteOff():
		beat := s.engine.Beat()
		s.engine.LiveNote(rec.track, int(ev.Data1), 0, true)
		rec.mu.Lock()
		if on, ok := rec.open[int(ev.Data1)]; ok {
			delete(rec.open, int(ev.Data1))
			rec.notes = append(rec.notes, model.Note{Start: on - rec.startBeat, Length: math.Max(0.05, beat-on), Key: int(ev.Data1), Vel: 0.9})
		}
		rec.mu.Unlock()
	}
}

// RecordStop closes the take, writes the audio to recordings/, and lands the
// clip. One undo entry covers the whole intent.
func (s *Session) RecordStop() (string, error) {
	s.recMu.Lock()
	rec := s.rec
	s.rec = nil
	s.recMu.Unlock()
	if rec == nil {
		return "", errors.New("wisp: not recording")
	}
	// Monitoring off when the take closes: a monitor left on with no take is a
	// feedback loop waiting for the next click.
	s.engine.Monitor(false)
	s.recMu.Lock()
	s.dev.Monitor = false
	s.recMu.Unlock()
	s.saveDevices()
	stopBeat := math.Max(s.engine.Beat(), rec.startBeat)
	if rec.kind == model.TrackAudio {
		// Stop the loop watcher before the take closes, so a wrap cannot land a
		// pass while the last one is being written.
		close(rec.quit)
		<-rec.watchDone
		return s.stopAudioTake(rec, stopBeat)
	}
	return s.stopMIDITake(rec, stopBeat)
}

func (s *Session) stopAudioTake(rec *recording, stopBeat float64) (string, error) {
	if rec.in != nil {
		rec.in.Stop()
	}
	<-rec.done
	rec.mu.Lock()
	data := rec.chunks
	rec.chunks = nil
	start := rec.roundStart
	pushed := rec.undoPushed
	passes := rec.passes
	rec.mu.Unlock()
	if len(data) == 0 {
		if passes > 0 {
			return fmt.Sprintf("kept %d passes", passes), nil
		}
		return "", errors.New("wisp: the take is empty — check the input device")
	}
	clip, err := s.landAudio(rec, data, start, !pushed)
	if err != nil {
		return "", err
	}
	out := fmt.Sprintf("took %.2f beats → %s", clip.Length, clip.Audio.Path)
	if passes > 0 {
		out = fmt.Sprintf("kept %d passes → %s", passes+1, clip.Audio.Path)
	}
	return out, nil
}

// landAudio writes one pass to recordings/ and appends it as a clip at start.
// undo pushes the single entry the whole intent is covered by; a loop
// performance lands many passes under one.
func (s *Session) landAudio(rec *recording, data []float32, start float64, undo bool) (*model.Clip, error) {
	t := s.proj.Track(rec.track)
	if t == nil {
		return nil, errors.New("wisp: the armed track disappeared")
	}
	dir := s.recordingsDir()
	path := filepath.Join(dir, s.takeName())
	if err := audio.WriteWAV(path, data, s.proj.SampleRate); err != nil {
		return nil, err
	}
	frames := int64(len(data) / 2)
	length := float64(frames) / float64(s.proj.SampleRate) * s.proj.BPM / 60
	if length <= 0 {
		length = 0.25
	}
	ref := &model.AudioRef{Path: path, Name: filepath.Base(path), SampleRate: s.proj.SampleRate, Channels: 2, Frames: frames}
	land := math.Max(0, start-rec.latencyBeats)
	if undo {
		s.PushUndo()
		rec.mu.Lock()
		rec.undoPushed = true
		rec.mu.Unlock()
	}
	clip := &model.Clip{ID: model.NewID("clp"), Name: s.takeLabel(rec), Kind: model.ClipAudio,
		Start: land, Length: length, Gain: 1, Stretch: 1, Audio: ref}
	t.Clips = append(t.Clips, clip)
	s.SelTrack = t.ID
	s.SelClip = clip.ID
	s.Touch()
	s.Logf("agent", "Recorded %s (%.2fs) to %s at beat %.3f (latency %.0f ms compensated)", t.Name, float64(frames)/float64(s.proj.SampleRate), filepath.Base(path), land, (start-land)*60/s.proj.BPM*1000)
	s.SetNotice(fmt.Sprintf("Take %.1fs on %s", float64(frames)/float64(s.proj.SampleRate), t.Name))
	return clip, nil
}

// takeName is the file name for one pass. A counter keeps the passes of a loop
// performance apart even when they land in the same second.
func (s *Session) takeName() string {
	now := time.Now().Format("20060102-150405")
	s.recMu.Lock()
	s.takeSeq++
	seq := s.takeSeq
	s.recMu.Unlock()
	return fmt.Sprintf("take-%s-%02d.wav", now, seq%100)
}

func (s *Session) takeLabel(rec *recording) string {
	if rec.passes == 0 {
		return "Take"
	}
	return fmt.Sprintf("Take %d", rec.passes+1)
}

// rotateTake closes the pass in flight into its own clip and starts the next one
// at the loop start. Called from the loop watcher; the take keeps recording.
func (s *Session) rotateTake(rec *recording) {
	rec.mu.Lock()
	data := rec.chunks
	rec.chunks = nil
	start := rec.roundStart
	rec.roundStart = s.proj.Loop.Start
	// The first pass pushes the undo entry the whole performance shares; later
	// passes join it, so one undo removes every clip of the take.
	first := !rec.undoPushed
	rec.mu.Unlock()
	if len(data) == 0 {
		return
	}
	if _, err := s.landAudio(rec, data, start, first); err != nil {
		s.Logf("error", "pass %d: %v", rec.passes+1, err)
		return
	}
	rec.mu.Lock()
	rec.passes++
	rec.mu.Unlock()
}

// watchLoop closes a pass on every loop wrap so a repeated take is one clip per
// pass. It polls the playhead: the engine renders on the audio thread and must
// not call back into the session from there.
func (s *Session) watchLoop(rec *recording) {
	defer close(rec.watchDone)
	last := s.engine.Beat()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-rec.quit:
			return
		case <-tick.C:
			if !s.proj.Loop.Enabled || rec.punchEnd > 0 {
				last = s.engine.Beat()
				continue
			}
			beat := s.engine.Beat()
			// A wrap shows up as the playhead jumping back; a small step back is
			// a user seek and must not cut a pass.
			if beat < last-0.5 {
				s.rotateTake(rec)
			}
			last = beat
		}
	}
}

func (s *Session) stopMIDITake(rec *recording, stopBeat float64) (string, error) {
	if rec.midi != nil {
		rec.midi.Stop()
	}
	// A key still held when the button is released is closed at the stop beat,
	// never left hanging into the next take.
	rec.mu.Lock()
	for key, on := range rec.open {
		rec.notes = append(rec.notes, model.Note{Start: on - rec.startBeat, Length: math.Max(0.05, stopBeat-on), Key: key, Vel: 0.9})
	}
	rec.open = map[int]float64{}
	notes := append([]model.Note(nil), rec.notes...)
	rec.mu.Unlock()
	if len(notes) == 0 {
		return "", errors.New("wisp: no MIDI came in — connect a port or use midi.feed")
	}
	t := s.proj.Track(rec.track)
	if t == nil {
		return "", errors.New("wisp: the armed track disappeared")
	}
	s.PushUndo()
	var clip *model.Clip
	for _, c := range t.Clips {
		if c.ID == rec.clip {
			clip = c
		}
	}
	if clip == nil {
		clip = &model.Clip{ID: model.NewID("clp"), Name: "Take", Kind: model.ClipMIDI,
			Start: rec.startBeat, Length: math.Max(stopBeat-rec.startBeat, 1), Gain: 1}
		t.Clips = append(t.Clips, clip)
	}
	for _, n := range notes {
		clip.Notes = append(clip.Notes, model.Note{Start: n.Start + (rec.startBeat - clip.Start), Length: n.Length, Key: n.Key, Vel: n.Vel})
	}
	sort.SliceStable(clip.Notes, func(i, j int) bool { return clip.Notes[i].Start < clip.Notes[j].Start })
	s.SelTrack = t.ID
	s.SelClip = clip.ID
	s.Touch()
	s.Logf("agent", "Recorded %d notes on %s", len(notes), t.Name)
	return fmt.Sprintf("recorded %d notes", len(notes)), nil
}

// FeedMIDI injects a channel message as if it came from a port. This is the
// agent's keyboard and the CI machine's device: same path, same recording.
func (s *Session) FeedMIDI(ev audio.MIDIEvent) error {
	s.recMu.Lock()
	rec := s.rec
	s.recMu.Unlock()
	if rec == nil || rec.kind != model.TrackMIDI {
		// Not recording: still monitor, so a note is heard.
		t := s.auditionTrack()
		if t == nil {
			return errors.New("wisp: no MIDI track to play into")
		}
		if ev.NoteOn() {
			s.engine.LiveNote(t.ID, int(ev.Data1), float64(ev.Data2)/127, false)
		} else if ev.NoteOff() {
			s.engine.LiveNote(t.ID, int(ev.Data1), 0, true)
		}
		return nil
	}
	s.midiEvent(rec, ev)
	return nil
}

func (s *Session) auditionTrack() *model.Track {
	if t := s.proj.Track(s.SelTrack); t != nil && t.Kind == model.TrackMIDI {
		return t
	}
	for _, t := range s.proj.Tracks {
		if t.Arm && t.Kind == model.TrackMIDI {
			return t
		}
	}
	for _, t := range s.proj.Tracks {
		if t.Kind == model.TrackMIDI {
			return t
		}
	}
	return nil
}

// SetMetronome turns the click on or off and sets its level.
func (s *Session) SetMetronome(on bool, level float64) {
	s.PushUndo()
	s.proj.Metronome.Enabled = on
	if level > 0 {
		s.proj.Metronome.Level = math.Min(1, level)
	}
	s.Touch()
}

// inputDevice opens a capture endpoint, through the session hook when one is
// installed so tests never touch real hardware.
func (s *Session) inputDevice(id, sr int) (audio.Input, error) {
	if s.openInput != nil {
		return s.openInput(id, sr)
	}
	return audio.OpenInput(id, sr)
}

func (s *Session) midiDevice(id int, fn func(audio.MIDIEvent)) (audio.MIDIInput, error) {
	if s.openMIDI != nil {
		return s.openMIDI(id, fn)
	}
	return audio.OpenMIDIInput(id, fn)
}

// recordingsDir keeps takes next to the project, so a copied project folder
// still plays.
func (s *Session) recordingsDir() string {
	base := filepath.Dir(s.path)
	if s.path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "recordings"
		}
		base = filepath.Join(home, "Music", "Wisp")
	}
	return filepath.Join(base, "recordings")
}
