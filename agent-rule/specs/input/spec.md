# input Specification

## Purpose

input behavior and requirements.

## Requirements

### Requirement: The device is optional, the path is not

Audio input and MIDI input SHALL sit behind an interface the engine can be built
without. A machine with no capture device MUST fail with a named error
(`ErrNoInputDevice` / `ErrNoMIDIDevice`) and MUST NOT panic, hang or write a
zero-length take that looks like a recording. Device enumeration SHALL return an
empty list rather than an error on such a machine, so `wisp input list` works
everywhere.

#### Scenario: No microphone present

- **WHEN** `record.start` runs on a machine with zero capture devices
- **THEN** the command fails with a message naming the missing device
- **AND** the transport state, the project and the undo stack are unchanged

### Requirement: A take lands where the playhead was

Recording SHALL be measured against the playhead, not the wall clock. A take
starts at the beat the transport was on when recording began, lands as an audio
clip at that beat on the armed audio track (a new audio track when none is
armed), and its length follows from the frames captured at the project rate.
Undo MUST remove the take in one entry.

#### Scenario: Record four beats

- **WHEN** the transport is at beat 8 and `record.start` runs for one bar of
  4/4 at 120 BPM on an armed audio track
- **THEN** a clip appears at beat 8 with length near 4 beats
- **AND** it is backed by a wav in `recordings/`
- **AND** one undo removes clip and file reference together

### Requirement: MIDI input reaches the instrument and the clip

MIDI messages from an input port SHALL be delivered both as live monitoring on
the armed MIDI track and, while recording, as notes overdubbed into a clip at
the playhead. A note that is still held when recording stops MUST be closed at
the stop beat, never left hanging. The same path SHALL be feedable from a
command (`midi.feed`) so an agent and a test can drive it without hardware.

#### Scenario: A note is recorded and released

- **WHEN** note-on C4 arrives at beat 2 and note-off at beat 3 while recording
- **THEN** the target clip holds a note at start 2 with length 1
- **AND** `midi.feed` produces the identical note from a command

### Requirement: Time-stretch keeps pitch, pitch-shift keeps length

An audio clip SHALL expose a stretch factor (duration multiplier) and a pitch
offset in semitones. Stretching by 2 MUST double the clip's audible length while
keeping its fundamental frequency; shifting by +12 MUST double the frequency
while keeping the length. Both SHALL be computed offline and cached per
(path, stretch, pitch, rate) so playback never runs the stretcher on the audio
thread. Stretch and pitch MUST be part of the engine signature: changing either
rebuilds the clip.

#### Scenario: A sine survives the stretcher

- **WHEN** a 440 Hz sine clip is stretched by 2
- **THEN** the rendered range holds twice as many cycles at the same frequency
- **AND** `clip.pitch +12` renders twice the frequency at the same length

### Requirement: The metronome is a monitor, not a mix element

The metronome SHALL click on every beat while playing, accent the first beat of
the bar, and MUST NOT appear in an offline render. Its state is a project field,
so it round-trips through save and undo, and it is reachable from the window,
the bridge and `wisp exec metronome`.

#### Scenario: Clicks stay out of the bounce

- **WHEN** the metronome is on and the project is rendered
- **THEN** playback clicks on each beat
- **AND** the rendered wav contains no click energy before the first note
