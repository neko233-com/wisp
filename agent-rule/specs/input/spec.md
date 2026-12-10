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

The chosen device SHALL be remembered per machine in
`%AppData%\Wisp\devices.json`, not in the project: two machines sharing a project
have different hardware. A remembered id that no longer exists MUST fall back to
the default device with a log line instead of failing the take. The list output
SHALL mark which endpoint is selected.

#### Scenario: No microphone present

- **WHEN** `record.start` runs on a machine with zero capture devices
- **THEN** the command fails with a message naming the missing device
- **AND** the transport state, the project and the undo stack are unchanged

#### Scenario: The remembered device is gone

- **WHEN** devices.json names device 3 and the machine now reports one endpoint
- **THEN** the take opens the default device
- **AND** the log names the fallback once, and the take still lands

### Requirement: A take lands where the playhead was

Recording SHALL be measured against the playhead, not the wall clock. A take
starts at the beat the transport was on when recording began, lands as an audio
clip at that beat on the armed audio track (a new audio track when none is
armed), and its length follows from the frames captured at the project rate.
Undo MUST remove the take in one entry.

A count-in SHALL be available: with `countIn` bars set, the transport rolls from
`startBeat - countIn * numerator` so the click is heard first, and every frame or
note captured before `startBeat` MUST be dropped. The take's first sample is the
playhead's, not the count-in's.

#### Scenario: Record four beats

- **WHEN** the transport is at beat 8 and `record.start` runs for one bar of
  4/4 at 120 BPM on an armed audio track
- **THEN** a clip appears at beat 8 with length near 4 beats
- **AND** it is backed by a wav in `recordings/`
- **AND** one undo removes clip and file reference together

#### Scenario: One bar of count-in

- **WHEN** `record.start` runs with `countIn 1` at beat 8 in 4/4
- **THEN** the transport starts at beat 4 and the click plays from there
- **AND** the clip still starts at beat 8
- **AND** the wav contains no samples captured before beat 8

### Requirement: MIDI input reaches the instrument and the clip

MIDI messages from an input port SHALL be delivered both as live monitoring on
the armed MIDI track and, while recording, as notes overdubbed into a clip at
the playhead. A note that is still held when recording stops MUST be closed at
the stop beat, never left hanging. The same path SHALL be feedable from a
command (`midi.feed`) so an agent and a test can drive it without hardware.

Notes arriving during a count-in are monitoring only: they MUST NOT be written
into the take that starts later.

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

A loop wrap SHALL reset the click in flight: the sample that was sounding at the
loop end must not bleed past the jump, or the downbeat arrives under a tail.

#### Scenario: Clicks stay out of the bounce

- **WHEN** the metronome is on and the project is rendered
- **THEN** playback clicks on each beat
- **AND** the rendered wav contains no click energy before the first note

#### Scenario: A wrap cuts the click

- **WHEN** playback wraps from the loop end to the loop start
- **THEN** the click tail from the loop end is dropped
- **AND** the loop-start downbeat is heard at full level

### Requirement: Input monitoring is opt-in and never sticks

Monitoring SHALL be off by default and SHALL be a per-session choice, not
project data: it depends on the room, not the song. When on, captured blocks are
mixed into the output so a player hears the input, and the session SHALL expose
the input peak so a meter can show it. Closing the take MUST turn monitoring
back off; a monitor that stays on after record is a feedback loop waiting for
the next click.

#### Scenario: Monitor on, then record stops

- **WHEN** monitoring is on and a take is closed
- **THEN** captured audio was audible while recording
- **AND** monitoring is off afterwards
- **AND** the input peak reads zero once the device is closed
