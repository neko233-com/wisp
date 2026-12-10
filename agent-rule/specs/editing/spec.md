# editing Specification

## Purpose

editing behavior and requirements.

## Requirements

### Requirement: An edit is reachable from every surface

Every document edit SHALL be one named command on the session, and that command
MUST be reachable from the GUI, the HTTP bridge and `wisp exec` without a second
implementation. A feature that exists on only one surface is incomplete.

#### Scenario: Split a clip three ways

- **WHEN** a MIDI clip is split at a beat inside it, from the S key, the bridge
  or `clip.split`
- **THEN** the source keeps its start and the new length
- **AND** notes after the cut move to the new clip with `start` rebased so they
  still play at the same absolute beat
- **AND** an audio clip's `offset` advances by the cut so the waveform stays
  aligned

#### Scenario: A send is a second path

- **WHEN** a track sends to a bus
- **THEN** the direct signal is unchanged and the bus adds on top
- **AND** a pre-fader send keeps feeding the bus with the fader down, while a
  post-fader send follows the fader
- **AND** a send to a non-bus, a send from a bus, and a send to the parent bus
  are rejected with a message

### Requirement: Undo is one entry per intent

A drag, a split, a bounce, or an automation write SHALL push exactly one undo
snapshot. Restoring it MUST return the document, including notes a bounce
replaced, to the state before the intent.

#### Scenario: Bounce is reversible

- **WHEN** a MIDI clip is bounced to audio
- **THEN** the clip becomes an audio clip backed by a file in `bounces/`
- **AND** undo brings back the MIDI clip with its notes intact

### Requirement: mp3 is a delivery format, never a dependency

The engine SHALL stay dependency-free. mp3 export MAY transcode through an
external ffmpeg, and MUST fail with a message naming the missing binary instead
of writing a file that is not an mp3. The transcode is a child process and MUST
not open a console window.
