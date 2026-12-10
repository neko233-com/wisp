package session

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/neko233-com/wisp/internal/model"
	"github.com/neko233-com/wisp/internal/sound"
)

// This file holds the edit operations a DAW cannot ship without: cutting a clip,
// moving one, editing a note, changing an insert parameter, wiring a send. They
// live outside session.go because that file is about the document's lifecycle;
// these are the edits themselves. Every method assumes the caller already holds
// the exec lock (Call does) and pushes undo once per user intent.

func (s *Session) trackOf(trackID string) (*model.Track, error) {
	t := s.proj.Track(trackID)
	if t == nil {
		return nil, fmt.Errorf("unknown track %q", trackID)
	}
	return t, nil
}

func (s *Session) clipOf(t *model.Track, clipID string) (*model.Clip, error) {
	for _, c := range t.Clips {
		if c.ID == clipID {
			return c, nil
		}
	}
	return nil, fmt.Errorf("unknown clip %q on %s", clipID, t.Name)
}

// SplitClip cuts a clip at an absolute beat and returns the right-hand piece.
// Audio keeps its place in the source through offset; MIDI splits its notes so
// nothing plays twice or falls into the gap.
func (s *Session) SplitClip(trackID, clipID string, at float64) (*model.Clip, error) {
	t, err := s.trackOf(trackID)
	if err != nil {
		return nil, err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return nil, err
	}
	if at <= c.Start || at >= c.Start+c.Length {
		return nil, fmt.Errorf("split at %.3f is outside %s (%.3f..%.3f)",
			at, c.Name, c.Start, c.Start+c.Length)
	}
	cut := at - c.Start // beats into the clip

	right := *c
	right.ID = model.NewID("clp")
	right.Start = at
	right.Length = c.Length - cut
	right.FadeIn = 0
	if c.Kind == model.ClipAudio {
		right.Offset = c.Offset + cut
	}
	if c.Kind == model.ClipMIDI {
		right.Notes = nil
		keep := c.Notes[:0]
		for _, n := range c.Notes {
			if n.Start < cut {
				keep = append(keep, n)
				continue
			}
			n.Start -= cut
			right.Notes = append(right.Notes, n)
		}
		c.Notes = keep
		right.SortNotes()
	}

	s.PushUndo()
	c.Length = cut
	c.FadeOut = 0
	t.Clips = append(t.Clips, &right)
	s.SelTrack = t.ID
	s.SelClip = right.ID
	s.Touch()
	s.Logf("agent", "Split %s at %.2f", c.Name, at)
	return &right, nil
}

// DuplicateClip copies a clip to a new start beat, notes and audio offset and
// all. It is the operation that makes a loop out of four bars.
func (s *Session) DuplicateClip(trackID, clipID string, at float64) (*model.Clip, error) {
	t, err := s.trackOf(trackID)
	if err != nil {
		return nil, err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return nil, err
	}
	dup := *c
	dup.ID = model.NewID("clp")
	dup.Start = at
	dup.Notes = append([]model.Note(nil), c.Notes...)
	s.PushUndo()
	t.Clips = append(t.Clips, &dup)
	s.SelTrack = t.ID
	s.SelClip = dup.ID
	s.Touch()
	s.Logf("agent", "Duplicated %s to %.2f", c.Name, at)
	return &dup, nil
}

// MoveClip puts a clip on another track (or the same one) at a new beat.
func (s *Session) MoveClip(trackID, clipID, targetTrack string, start float64) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return err
	}
	if targetTrack == "" {
		targetTrack = trackID
	}
	dst, err := s.trackOf(targetTrack)
	if err != nil {
		return err
	}
	if dst.Kind == model.TrackBus {
		return fmt.Errorf("cannot place a clip on bus %s", dst.Name)
	}
	if start < 0 {
		return fmt.Errorf("clip start %.3f is negative", start)
	}
	s.PushUndo()
	if dst != t {
		out := t.Clips[:0]
		for _, x := range t.Clips {
			if x.ID != c.ID {
				out = append(out, x)
			}
		}
		t.Clips = out
		dst.Clips = append(dst.Clips, c)
	}
	c.Start = start
	s.SelTrack = dst.ID
	s.SelClip = c.ID
	s.Touch()
	return nil
}

// ResizeClip sets a clip's length in beats.
func (s *Session) ResizeClip(trackID, clipID string, length float64) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return err
	}
	if length <= 0 {
		return fmt.Errorf("clip length must be positive, got %.3f", length)
	}
	s.PushUndo()
	c.Length = length
	s.Touch()
	return nil
}

// ClipPatch is the set of clip fields an edit may touch. Pointers mean "leave
// it alone": a nil field is not a request to zero the value.
type ClipPatch struct {
	Name    *string
	Color   *string
	Start   *float64
	Length  *float64
	Offset  *float64
	Gain    *float64
	FadeIn  *float64
	FadeOut *float64
	Loop    *bool
	Stretch *float64
	Pitch   *float64
}

// SetClip applies a patch, rejecting values that would make the clip unreadable.
func (s *Session) SetClip(trackID, clipID string, p ClipPatch) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return err
	}
	if p.Length != nil && *p.Length <= 0 {
		return fmt.Errorf("clip length must be positive, got %.3f", *p.Length)
	}
	if p.Start != nil && *p.Start < 0 {
		return fmt.Errorf("clip start %.3f is negative", *p.Start)
	}
	s.PushUndo()
	if p.Name != nil {
		c.Name = *p.Name
	}
	if p.Color != nil {
		c.Color = *p.Color
	}
	if p.Start != nil {
		c.Start = *p.Start
	}
	if p.Length != nil {
		c.Length = *p.Length
	}
	if p.Offset != nil {
		c.Offset = *p.Offset
	}
	if p.Gain != nil {
		c.Gain = *p.Gain
	}
	if p.FadeIn != nil {
		c.FadeIn = *p.FadeIn
	}
	if p.FadeOut != nil {
		c.FadeOut = *p.FadeOut
	}
	if p.Loop != nil {
		c.Loop = *p.Loop
	}
	if p.Stretch != nil {
		if *p.Stretch < 0.0625 || *p.Stretch > 16 {
			return fmt.Errorf("stretch %.3f is outside 0.0625..16", *p.Stretch)
		}
		old := c.Stretch
		if old <= 0 {
			old = 1
		}
		c.Stretch = *p.Stretch
		if p.Length == nil {
			c.Length = c.Length / old * *p.Stretch
		}
	}
	if p.Pitch != nil {
		if *p.Pitch < -48 || *p.Pitch > 48 {
			return fmt.Errorf("pitch %.1f is outside -48..48 semitones", *p.Pitch)
		}
		c.Pitch = *p.Pitch
	}
	s.Touch()
	return nil
}

// SetClipStretch changes an audio clip's duration multiplier. The clip grows or
// shrinks with the source, so the whole take stays visible: setting 2 on a
// four-beat clip makes an eight-beat clip that plays the same audio at half
// speed, pitch unchanged.
func (s *Session) SetClipStretch(trackID, clipID string, ratio float64) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return err
	}
	if c.Kind != model.ClipAudio {
		return fmt.Errorf("stretch applies to audio clips; %s is %s", c.Name, c.Kind)
	}
	if ratio < 0.0625 || ratio > 16 {
		return fmt.Errorf("stretch %.3f is outside 0.0625..16", ratio)
	}
	old := c.Stretch
	if old <= 0 {
		old = 1
	}
	s.PushUndo()
	c.Stretch = ratio
	c.Length = c.Length / old * ratio
	s.Touch()
	return nil
}

// SetClipPitch transposes an audio clip by semitones without changing its
// length.
func (s *Session) SetClipPitch(trackID, clipID string, semitones float64) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return err
	}
	if c.Kind != model.ClipAudio {
		return fmt.Errorf("pitch applies to audio clips; %s is %s", c.Name, c.Kind)
	}
	if semitones < -48 || semitones > 48 {
		return fmt.Errorf("pitch %.1f is outside -48..48 semitones", semitones)
	}
	s.PushUndo()
	c.Pitch = semitones
	s.Touch()
	return nil
}

// Notes returns a clip's notes in playing order, which is the order the edit
// commands index them by.
func (s *Session) Notes(trackID, clipID string) ([]model.Note, error) {
	t, err := s.trackOf(trackID)
	if err != nil {
		return nil, err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return nil, err
	}
	return append([]model.Note(nil), c.Notes...), nil
}

// SetNote edits one note by index in the clip's sorted order.
func (s *Session) SetNote(trackID, clipID string, index int, key *int, start, length, vel *float64) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(c.Notes) {
		return fmt.Errorf("note index %d out of range (clip has %d)", index, len(c.Notes))
	}
	if length != nil && *length <= 0 {
		return fmt.Errorf("note length must be positive, got %.3f", *length)
	}
	if start != nil && *start < 0 {
		return fmt.Errorf("note start %.3f is negative", *start)
	}
	s.PushUndo()
	n := &c.Notes[index]
	if key != nil {
		if *key < 0 || *key > 127 {
			return fmt.Errorf("key %d is outside 0..127", *key)
		}
		n.Key = *key
	}
	if start != nil {
		n.Start = *start
	}
	if length != nil {
		n.Length = *length
	}
	if vel != nil {
		n.Vel = *vel
	}
	c.SortNotes()
	s.Touch()
	return nil
}

// DeleteNote removes one note by index.
func (s *Session) DeleteNote(trackID, clipID string, index int) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	c, err := s.clipOf(t, clipID)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(c.Notes) {
		return fmt.Errorf("note index %d out of range (clip has %d)", index, len(c.Notes))
	}
	s.PushUndo()
	c.Notes = append(c.Notes[:index], c.Notes[index+1:]...)
	s.Touch()
	return nil
}

// SetFXParam changes one insert parameter. target is a track id or "master".
func (s *Session) SetFXParam(target string, index int, key string, value float64) error {
	slots, err := s.fxChain(target)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(*slots) {
		return fmt.Errorf("fx index %d out of range (%d slots)", index, len(*slots))
	}
	slot := &(*slots)[index]
	if slot.Params == nil {
		slot.Params = map[string]float64{}
	}
	s.PushUndo()
	slot.Params[key] = value
	s.Touch()
	return nil
}

// SetFXMix sets the dry/wet of an insert.
func (s *Session) SetFXMix(target string, index int, mix float64) error {
	slots, err := s.fxChain(target)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(*slots) {
		return fmt.Errorf("fx index %d out of range (%d slots)", index, len(*slots))
	}
	s.PushUndo()
	(*slots)[index].Mix = mix
	s.Touch()
	return nil
}

// SetFXBypass toggles an insert without removing it.
func (s *Session) SetFXBypass(target string, index int, on bool) error {
	slots, err := s.fxChain(target)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(*slots) {
		return fmt.Errorf("fx index %d out of range (%d slots)", index, len(*slots))
	}
	s.PushUndo()
	(*slots)[index].Bypass = on
	s.Touch()
	return nil
}

func (s *Session) fxChain(target string) (*[]model.FXSlot, error) {
	if target == "master" {
		return &s.proj.MasterFX, nil
	}
	t, err := s.trackOf(target)
	if err != nil {
		return nil, err
	}
	return &t.FX, nil
}

// SetInstrument switches a MIDI track's instrument and merges parameters. A
// plugin change resets the parameter map to that plugin's defaults first, so a
// knob from the old instrument cannot leak into the new one.
// knownInstrument accepts the built-in synth and drum kit by their short or
// full id, plus anything the plugin registry actually registered.
func (s *Session) knownInstrument(id string) bool {
	switch id {
	case "wisp.synth", "synth", "wisp.drums", "drums":
		return true
	}
	if s.reg == nil {
		return false
	}
	_, ok := s.reg.Get(id)
	return ok
}

func (s *Session) SetInstrument(trackID, pluginID string, params map[string]float64) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	if t.Kind != model.TrackMIDI {
		return fmt.Errorf("%s is a %s track, not midi", t.Name, t.Kind)
	}
	if pluginID != "" && pluginID != t.Instrument.Plugin {
		if !s.knownInstrument(pluginID) {
			return fmt.Errorf("unknown instrument %q", pluginID)
		}
		specs := sound.InstrumentSpecs(pluginID)
		s.PushUndo()
		t.Instrument.Plugin = pluginID
		t.Instrument.Params = map[string]float64{}
		for _, spec := range specs {
			t.Instrument.Params[spec.ID] = spec.Default
		}
	} else {
		s.PushUndo()
	}
	if t.Instrument.Params == nil {
		t.Instrument.Params = map[string]float64{}
	}
	for k, v := range params {
		t.Instrument.Params[k] = v
	}
	s.Touch()
	return nil
}

// AddSend wires a track to a bus. The bus must exist, must not be the track's
// own parent (that would double it), and a bus cannot send.
func (s *Session) AddSend(trackID, target string, level float64, pre bool) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	if t.Kind == model.TrackBus {
		return fmt.Errorf("%s is a bus; buses cannot send", t.Name)
	}
	dst := s.proj.Track(target)
	if dst == nil {
		return fmt.Errorf("unknown send target %q", target)
	}
	if dst.Kind != model.TrackBus {
		return fmt.Errorf("send target %s is a %s track, not a bus", dst.Name, dst.Kind)
	}
	if t.ParentID == target {
		return fmt.Errorf("%s already routes into %s as its parent", t.Name, dst.Name)
	}
	for _, existing := range t.Sends {
		if existing.Target == target {
			return fmt.Errorf("%s already sends to %s", t.Name, dst.Name)
		}
	}
	if level <= 0 {
		level = 0.5
	}
	s.PushUndo()
	t.Sends = append(t.Sends, model.Send{Target: target, Level: level, Pre: pre})
	s.Touch()
	s.Logf("agent", "Sent %s to %s at %.2f", t.Name, dst.Name, level)
	return nil
}

// SetSend changes the level or pre/post of an existing send.
func (s *Session) SetSend(trackID string, index int, level *float64, pre *bool) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(t.Sends) {
		return fmt.Errorf("send index %d out of range (%d sends)", index, len(t.Sends))
	}
	s.PushUndo()
	if level != nil {
		t.Sends[index].Level = *level
	}
	if pre != nil {
		t.Sends[index].Pre = *pre
	}
	s.Touch()
	return nil
}

// RemoveSend deletes a send by index.
func (s *Session) RemoveSend(trackID string, index int) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	if index < 0 || index >= len(t.Sends) {
		return fmt.Errorf("send index %d out of range (%d sends)", index, len(t.Sends))
	}
	s.PushUndo()
	t.Sends = append(t.Sends[:index], t.Sends[index+1:]...)
	s.Touch()
	return nil
}

func (s *Session) envelope(trackID, param string) (*model.Envelope, error) {
	t, err := s.trackOf(trackID)
	if err != nil {
		return nil, err
	}
	if param == "" {
		return nil, fmt.Errorf("automation needs a param (volume, pan)")
	}
	if t.Automation == nil {
		t.Automation = map[string]*model.Envelope{}
	}
	e := t.Automation[param]
	if e == nil {
		e = &model.Envelope{Param: param}
		t.Automation[param] = e
	}
	return e, nil
}

// SetAutomationPoint adds or replaces a point at a beat. Two points on the same
// beat would make the curve ambiguous, so the later call wins.
func (s *Session) SetAutomationPoint(trackID, param string, beat, value, curve float64) error {
	if beat < 0 {
		return fmt.Errorf("automation beat %.3f is negative", beat)
	}
	e, err := s.envelope(trackID, param)
	if err != nil {
		return err
	}
	s.PushUndo()
	replaced := false
	for i := range e.Points {
		if e.Points[i].Beat == beat {
			e.Points[i].Value = value
			e.Points[i].Curve = curve
			replaced = true
			break
		}
	}
	if !replaced {
		e.Points = append(e.Points, model.Point{Beat: beat, Value: value, Curve: curve})
	}
	sort.SliceStable(e.Points, func(i, j int) bool { return e.Points[i].Beat < e.Points[j].Beat })
	s.Touch()
	return nil
}

// RemoveAutomationPoint deletes the point nearest to a beat, within tolerance.
func (s *Session) RemoveAutomationPoint(trackID, param string, beat float64) error {
	e, err := s.envelope(trackID, param)
	if err != nil {
		return err
	}
	if len(e.Points) == 0 {
		return fmt.Errorf("no automation on %s/%s", trackID, param)
	}
	s.PushUndo()
	best, bestDist := -1, 0.0
	for i, p := range e.Points {
		d := p.Beat - beat
		if d < 0 {
			d = -d
		}
		if best < 0 || d < bestDist {
			best, bestDist = i, d
		}
	}
	e.Points = append(e.Points[:best], e.Points[best+1:]...)
	if len(e.Points) == 0 {
		delete(s.proj.Track(trackID).Automation, param)
	}
	s.Touch()
	return nil
}

// ClearAutomation drops a whole envelope.
func (s *Session) ClearAutomation(trackID, param string) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	s.PushUndo()
	delete(t.Automation, param)
	s.Touch()
	return nil
}

// SetTimeSig sets the meter. Denominators other than powers of two describe no
// meter anyone writes in, so they are refused instead of stored.
func (s *Session) SetTimeSig(num, den int) error {
	if num < 1 || num > 32 {
		return fmt.Errorf("meter numerator %d is outside 1..32", num)
	}
	switch den {
	case 1, 2, 4, 8, 16, 32:
	default:
		return fmt.Errorf("meter denominator %d is not a power of two up to 32", den)
	}
	s.PushUndo()
	s.proj.TimeSigNum = num
	s.proj.TimeSigDen = den
	s.Touch()
	return nil
}

// SetMasterGain sets the master fader.
func (s *Session) SetMasterGain(v float64) {
	s.PushUndo()
	s.proj.MasterGain = v
	s.Touch()
}

// DuplicateTrack deep-copies a track, its clips, inserts, sends and automation.
// A shallow copy would make two tracks share one clip slice, which is exactly
// the bug that shows up as an edit appearing on both.
func (s *Session) DuplicateTrack(trackID string) (*model.Track, error) {
	src := s.proj.Track(trackID)
	if src == nil {
		return nil, fmt.Errorf("unknown track %q", trackID)
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return nil, fmt.Errorf("copy %s: %w", src.Name, err)
	}
	dst := &model.Track{}
	if err := json.Unmarshal(raw, dst); err != nil {
		return nil, fmt.Errorf("copy %s: %w", src.Name, err)
	}
	dst.ID = model.NewID("trk")
	dst.Name = src.Name + " 2"
	dst.ParentID = src.ParentID
	dst.Color = pickColor(len(s.proj.Tracks))
	for _, c := range dst.Clips {
		c.ID = model.NewID("clp")
	}
	s.PushUndo()
	at := len(s.proj.Tracks)
	for i, t := range s.proj.Tracks {
		if t.ID == trackID {
			at = i + 1
			break
		}
	}
	s.proj.Tracks = append(s.proj.Tracks, nil)
	copy(s.proj.Tracks[at+1:], s.proj.Tracks[at:])
	s.proj.Tracks[at] = dst
	s.SelTrack = dst.ID
	s.SelClip = ""
	s.Touch()
	s.Logf("agent", "Duplicated track %s", src.Name)
	return dst, nil
}

// MoveTrack reorders a track. Index is clamped, because "move to the end" is a
// normal request and an out-of-range index is not an error worth failing on.
func (s *Session) MoveTrack(trackID string, index int) error {
	from := -1
	for i, t := range s.proj.Tracks {
		if t.ID == trackID {
			from = i
			break
		}
	}
	if from < 0 {
		return fmt.Errorf("unknown track %q", trackID)
	}
	if index < 0 {
		index = 0
	}
	if index >= len(s.proj.Tracks) {
		index = len(s.proj.Tracks) - 1
	}
	if index == from {
		return nil
	}
	s.PushUndo()
	t := s.proj.Tracks[from]
	rest := append(s.proj.Tracks[:from], s.proj.Tracks[from+1:]...)
	rest = append(rest, nil)
	copy(rest[index+1:], rest[index:])
	rest[index] = t
	s.proj.Tracks = rest
	s.Touch()
	return nil
}

// SetTrackFlag flips mute, solo or arm — the three per-track switches a mixer
// is expected to expose by command as well as by click.
func (s *Session) SetTrackFlag(trackID, flag string, on bool) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	s.PushUndo()
	switch flag {
	case "mute":
		t.Mute = on
	case "solo":
		t.Solo = on
	case "arm":
		t.Arm = on
	default:
		return fmt.Errorf("unknown flag %q (mute, solo, arm)", flag)
	}
	s.Touch()
	return nil
}

// SetTrackMix sets volume, pan or name of a track in one call.
func (s *Session) SetTrackMix(trackID string, volume, pan *float64, name *string) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	s.PushUndo()
	if volume != nil {
		t.Volume = *volume
	}
	if pan != nil {
		if *pan < -1 || *pan > 1 {
			return fmt.Errorf("pan %.2f is outside -1..1", *pan)
		}
		t.Pan = *pan
	}
	if name != nil && *name != "" {
		t.Name = *name
	}
	s.Touch()
	return nil
}

// --- command surface -------------------------------------------------------

// execEdits serves the edit commands. It reports whether the name was one of
// them, so exec can fall through to the older switch untouched.
func (s *Session) execEdits(name string, args map[string]any) (string, error, bool) {
	track := resolveTrack(s, args)
	clip := str(args["clip"])
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "clip.split":
		at, ok := argF(args, "at")
		if !ok {
			return "", fmt.Errorf("clip.split needs --arg at=<beat>"), true
		}
		c, err := s.SplitClip(track, clip, *at)
		if err != nil {
			return "", err, true
		}
		return "split into " + c.ID, nil, true

	case "clip.duplicate":
		at, ok := argF(args, "at")
		if !ok {
			return "", fmt.Errorf("clip.duplicate needs --arg at=<beat>"), true
		}
		c, err := s.DuplicateClip(track, clip, *at)
		if err != nil {
			return "", err, true
		}
		return "duplicated as " + c.ID, nil, true

	case "clip.move":
		at, ok := argF(args, "at")
		if !ok {
			return "", fmt.Errorf("clip.move needs --arg at=<beat>"), true
		}
		if err := s.MoveClip(track, clip, str(args["to"]), *at); err != nil {
			return "", err, true
		}
		return "moved", nil, true

	case "clip.resize":
		length, ok := argF(args, "length")
		if !ok {
			return "", fmt.Errorf("clip.resize needs --arg length=<beats>"), true
		}
		if err := s.ResizeClip(track, clip, *length); err != nil {
			return "", err, true
		}
		return "resized", nil, true

	case "clip.bounce":
		track := resolveTrack(s, args)
		if track == "" {
			return "", fmt.Errorf("clip.bounce needs --arg track=<id>"), true
		}
		clip := str(args["clip"])
		if clip == "" {
			return "", fmt.Errorf("clip.bounce needs --arg clip=<id>"), true
		}
		out, err := s.BounceClip(track, clip)
		if err != nil {
			return "", err, true
		}
		return fmt.Sprintf("bounced to %s (%.1f beats)", out.Name, out.Length), nil, true
	case "clip.set":
		patch := ClipPatch{}
		if v, ok := argF(args, "start"); ok {
			patch.Start = v
		}
		if v, ok := argF(args, "length"); ok {
			patch.Length = v
		}
		if v, ok := argF(args, "offset"); ok {
			patch.Offset = v
		}
		if v, ok := argF(args, "gain"); ok {
			patch.Gain = v
		}
		if v, ok := argF(args, "fadeIn"); ok {
			patch.FadeIn = v
		}
		if v, ok := argF(args, "fadeOut"); ok {
			patch.FadeOut = v
		}
		if raw, has := args["loop"]; has {
			on := toBool(raw)
			patch.Loop = &on
		}
		if v, ok := argF(args, "stretch"); ok {
			patch.Stretch = v
		}
		if v, ok := argF(args, "pitch"); ok {
			patch.Pitch = v
		}
		if raw, has := args["name"]; has {
			v := str(raw)
			patch.Name = &v
		}
		if raw, has := args["color"]; has {
			v := str(raw)
			patch.Color = &v
		}
		if err := s.SetClip(track, clip, patch); err != nil {
			return "", err, true
		}
		return "clip updated", nil, true

	case "clip.stretch":
		ratio, ok := argF(args, "ratio")
		if !ok {
			ratio, ok = argF(args, "value")
		}
		if !ok {
			return "", fmt.Errorf("clip.stretch needs --arg ratio=<duration multiplier>"), true
		}
		if err := s.SetClipStretch(track, clip, *ratio); err != nil {
			return "", err, true
		}
		return "stretched", nil, true

	case "clip.pitch":
		semi, ok := argF(args, "semitones")
		if !ok {
			semi, ok = argF(args, "value")
		}
		if !ok {
			return "", fmt.Errorf("clip.pitch needs --arg semitones=<offset>"), true
		}
		if err := s.SetClipPitch(track, clip, *semi); err != nil {
			return "", err, true
		}
		return "pitched", nil, true

	case "note.list":
		notes, err := s.Notes(track, clip)
		if err != nil {
			return "", err, true
		}
		return jsonString(notes), nil, true

	case "note.set":
		var key *int
		if v, ok := argF(args, "key"); ok {
			k := int(*v)
			key = &k
		}
		start, hasStart := argF(args, "start")
		length, hasLength := argF(args, "length")
		vel, hasVel := argF(args, "vel")
		idx := int(toFloat(args["index"]))
		if err := s.SetNote(track, clip, idx, key,
			pick(start, hasStart), pick(length, hasLength), pick(vel, hasVel)); err != nil {
			return "", err, true
		}
		return "note updated", nil, true

	case "note.delete":
		idx := int(toFloat(args["index"]))
		if err := s.DeleteNote(track, clip, idx); err != nil {
			return "", err, true
		}
		return "note deleted", nil, true

	case "fx.param":
		idx := int(toFloat(args["index"]))
		key := str(args["name"])
		if key == "" {
			return "", fmt.Errorf("fx.param needs --arg name=<param>"), true
		}
		value, ok := argF(args, "value")
		if !ok {
			return "", fmt.Errorf("fx.param needs --arg value=<number>"), true
		}
		target := str(args["target"])
		if target == "" {
			target = track
		}
		if err := s.SetFXParam(target, idx, key, *value); err != nil {
			return "", err, true
		}
		return "fx param set", nil, true

	case "fx.mix":
		idx := int(toFloat(args["index"]))
		mix, ok := argF(args, "mix")
		if !ok {
			return "", fmt.Errorf("fx.mix needs --arg mix=<0..1>"), true
		}
		target := str(args["target"])
		if target == "" {
			target = track
		}
		if err := s.SetFXMix(target, idx, *mix); err != nil {
			return "", err, true
		}
		return "fx mix set", nil, true

	case "fx.bypass":
		idx := int(toFloat(args["index"]))
		on := toBool(args["on"])
		target := str(args["target"])
		if target == "" {
			target = track
		}
		if err := s.SetFXBypass(target, idx, on); err != nil {
			return "", err, true
		}
		return "fx bypass set", nil, true

	case "instrument.set":
		params := map[string]float64{}
		if raw := str(args["params"]); raw != "" {
			if err := json.Unmarshal([]byte(raw), &params); err != nil {
				return "", fmt.Errorf("params is not a JSON object: %w", err), true
			}
		}
		if plugin := str(args["plugin"]); plugin != "" {
			if err := s.SetInstrument(track, plugin, params); err != nil {
				return "", err, true
			}
			return "instrument " + plugin, nil, true
		}
		if err := s.SetInstrument(track, "", params); err != nil {
			return "", err, true
		}
		return "instrument params set", nil, true

	case "send.add":
		target := str(args["target"])
		level := toFloat(args["level"])
		if err := s.AddSend(track, target, level, toBool(args["pre"])); err != nil {
			return "", err, true
		}
		return "send added", nil, true

	case "send.set":
		idx := int(toFloat(args["index"]))
		level, hasLevel := argF(args, "level")
		var pre *bool
		if raw, has := args["pre"]; has {
			v := toBool(raw)
			pre = &v
		}
		if err := s.SetSend(track, idx, pick(level, hasLevel), pre); err != nil {
			return "", err, true
		}
		return "send updated", nil, true

	case "send.remove":
		idx := int(toFloat(args["index"]))
		if err := s.RemoveSend(track, idx); err != nil {
			return "", err, true
		}
		return "send removed", nil, true

	case "automation.set":
		beat, ok := argF(args, "beat")
		if !ok {
			return "", fmt.Errorf("automation.set needs --arg beat=<beat>"), true
		}
		value, ok := argF(args, "value")
		if !ok {
			return "", fmt.Errorf("automation.set needs --arg value=<number>"), true
		}
		param := str(args["param"])
		if param == "" {
			param = "volume"
		}
		curve := toFloat(args["curve"])
		if err := s.SetAutomationPoint(track, param, *beat, *value, curve); err != nil {
			return "", err, true
		}
		return "automation point set", nil, true

	case "automation.remove":
		beat, ok := argF(args, "beat")
		if !ok {
			return "", fmt.Errorf("automation.remove needs --arg beat=<beat>"), true
		}
		param := str(args["param"])
		if param == "" {
			param = "volume"
		}
		if err := s.RemoveAutomationPoint(track, param, *beat); err != nil {
			return "", err, true
		}
		return "automation point removed", nil, true

	case "automation.clear":
		param := str(args["param"])
		if param == "" {
			param = "volume"
		}
		if err := s.ClearAutomation(track, param); err != nil {
			return "", err, true
		}
		return "automation cleared", nil, true

	case "timesig.set":
		num := int(toFloat(args["num"]))
		den := int(toFloat(args["den"]))
		if num == 0 {
			num = 4
		}
		if den == 0 {
			den = 4
		}
		if err := s.SetTimeSig(num, den); err != nil {
			return "", err, true
		}
		return fmt.Sprintf("%d/%d", num, den), nil, true

	case "master.gain":
		v, ok := argF(args, "value")
		if !ok {
			return "", fmt.Errorf("master.gain needs --arg value=<0..1>"), true
		}
		s.SetMasterGain(*v)
		return "master gain set", nil, true

	case "track.duplicate":
		t, err := s.DuplicateTrack(track)
		if err != nil {
			return "", err, true
		}
		return "duplicated as " + t.ID, nil, true

	case "track.move":
		index, ok := argF(args, "index")
		if !ok {
			return "", fmt.Errorf("track.move needs --arg index=<0-based>"), true
		}
		if err := s.MoveTrack(track, int(*index)); err != nil {
			return "", err, true
		}
		return "track moved", nil, true

	case "track.flag":
		flag := str(args["flag"])
		if flag == "" {
			flag = str(args["name"])
		}
		if err := s.SetTrackFlag(track, flag, toBool(args["on"])); err != nil {
			return "", err, true
		}
		return flag + " set", nil, true

	case "track.mix":
		vol, hasVol := argF(args, "volume")
		pan, hasPan := argF(args, "pan")
		var name *string
		if raw, has := args["name"]; has {
			v := str(raw)
			name = &v
		}
		if err := s.SetTrackMix(track, pick(vol, hasVol), pick(pan, hasPan), name); err != nil {
			return "", err, true
		}
		return "track updated", nil, true
	}
	return "", nil, false
}

// argF reads an optional number. A missing key and a key set to 0 are different
// requests: "leave the gain alone" versus "set the gain to zero".
func argF(args map[string]any, key string) (*float64, bool) {
	raw, ok := args[key]
	if !ok {
		return nil, false
	}
	v := toFloat(raw)
	return &v, true
}

func pick(v *float64, ok bool) *float64 {
	if !ok {
		return nil
	}
	return v
}

// DeleteClip removes a clip. There is no undo entry when nothing matched: a
// stray key press on empty space must not push an empty undo step.
func (s *Session) DeleteClip(trackID, clipID string) error {
	t, err := s.trackOf(trackID)
	if err != nil {
		return err
	}
	for i, c := range t.Clips {
		if c.ID != clipID {
			continue
		}
		s.PushUndo()
		t.Clips = append(t.Clips[:i], t.Clips[i+1:]...)
		if s.SelClip == clipID {
			s.SelClip = ""
		}
		s.Touch()
		return nil
	}
	return fmt.Errorf("unknown clip %q", clipID)
}
