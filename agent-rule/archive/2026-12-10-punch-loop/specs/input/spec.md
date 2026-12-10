# input Specification Delta

## MODIFIED Requirements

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

## ADDED Requirements

### Requirement: The count-in is visible while it runs

While a count-in is in progress the session SHALL expose how many beats remain
and how many the count-in has in total, so the window can show a countdown
instead of a bare red light. The value MUST reach zero exactly when the take
starts, and MUST read zero when no take is running.

#### Scenario: The counter runs down

- **WHEN** a take with one bar of count-in starts in 4/4 at beat 8
- **THEN** the remaining count reads 4
- **AND** it reads 0 once the transport reaches beat 8
