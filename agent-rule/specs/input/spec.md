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
SHALL mark which endpoint is selected, and SHALL print the latency offset.

The engine SHALL report the output queue the device is still holding, when the
platform can, so the latency number a user types has something real next to it.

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

Latency compensation SHALL be a per-machine offset in milliseconds: a take from a
device that reports 20 ms of input latency lands 20 ms before the playhead, so
the performance sits where it was played. Zero is the default and must leave the
take exactly on the playhead. Compensation applies to audio only — a MIDI port
carries no capture buffer — and it MUST NOT change the take's length.

A single take MAY override the remembered device; the override is for that take
and MUST NOT be written back to the machine settings.

**Punch** SHALL be a beat range on the take: `from` and `to` bound what is kept,
the clip starts at `from`, and captured audio outside the range is discarded
rather than trimmed after the fact. A punch range that does not overlap the take
MUST fail with a named error instead of landing an empty clip.

**Loop recording** SHALL keep every pass. With the loop enabled, each wrap of the
transport closes the current pass into its own clip and file and opens a new one
starting at the loop start, so a repeated take yields one clip per pass instead of
one long performance stitched across the loop. A take that never wraps SHALL
still be exactly one clip.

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

#### Scenario: Twenty milliseconds of input latency

- **WHEN** latency is 20 ms and `record.start` runs at beat 8 at 120 BPM
- **THEN** the clip starts at beat 7.96 (20 ms earlier)
- **AND** its length is unchanged by the compensation

#### Scenario: One take on another device

- **WHEN** `record.start` passes `device` while devices.json names a different id
- **THEN** the take opens the passed device
- **AND** devices.json still names the remembered one

#### Scenario: Punch in at 8.5 and out at 9.5

- **WHEN** the transport is at 8 and `record.start` passes `from=8.5 to=9.5`
- **THEN** the clip starts at 8.5 and is about one beat long
- **AND** the wav holds only the frames inside the range

#### Scenario: Two passes of a loop

- **WHEN** the loop is 4–8 and a take wraps once while recording
- **THEN** two clips exist, at beat 8 and at the loop start 4
- **AND** each is backed by its own wav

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

### Requirement: The count-in is visible while it runs

While a count-in is in progress the session SHALL expose how many beats remain
and how many the count-in has in total, so the window can show a countdown
instead of a bare red light. The value MUST reach zero exactly when the take
starts, and MUST read zero when no take is running.

#### Scenario: The counter runs down

- **WHEN** a take with one bar of count-in starts in 4/4 at beat 8
- **THEN** the remaining count reads 4
- **AND** it reads 0 once the transport reaches beat 8

### Requirement: Native device stacks without cgo

The device layer MUST reach ASIO and WASAPI with `CGO_ENABLED=0` and no SDK: COM
interfaces are driven by vtable slot, ASIO drivers by their exported C entry
points.

#### Scenario: The cgo gate stays green

- **WHEN** `pwsh tools/checks.ps1` runs
- **THEN** `go list -f '{{.CgoFiles}}' ./...` is empty and build, vet, test and
  `mygo vet` all pass

#### Scenario: ASIO is refused when absent, not faked

- **WHEN** no driver is registered under `HKLM\SOFTWARE\ASIO` and the backend is
  set to `asio`
- **THEN** Start fails naming ASIO, and `auto` continues to WASAPI

### Requirement: Output stack selection

A machine MUST be able to choose the output stack, and `auto` MUST prefer the
lowest-latency stack that actually opens.

#### Scenario: Auto on a machine with no ASIO driver

- **WHEN** the backend is `auto` and the default endpoint runs at 44.1 kHz
- **THEN** the mix plays through WASAPI with the project at 48 kHz, and the
  measured queue is reported (22 ms on the reference machine, against waveOut's
  64 ms)

#### Scenario: Explicit choice that cannot open

- **WHEN** the backend is set to a stack that fails to open
- **THEN** the error names that stack; another stack is not chosen silently

### Requirement: Rate conversion at the edge

A device whose rate differs from the project's MUST NOT change the project's
rate, and MUST NOT transpose a take.

#### Scenario: Capture from a 44.1 kHz endpoint into a 48 kHz project

- **WHEN** a take is recorded from an endpoint whose mix format is 44.1 kHz
- **THEN** the take is delivered at the project rate, at the same pitch, and a
  440 Hz tone still shows about 880 zero crossings per second after conversion
