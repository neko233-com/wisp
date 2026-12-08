# formats Specification

## Purpose

formats behavior and requirements.

## Requirements

### Requirement: Reaper project interoperability

Wisp SHALL import and export `.rpp` (REAPER project) files, preserving tempo,
track names, volume/pan, mute/solo, item positions, MIDI notes and referenced
audio files.

#### Scenario: Reaper round trip

- **WHEN** a `.rpp` file is imported and immediately exported again
- **THEN** tempo, track count, clip positions and every MIDI note survive
- **AND** names containing double quotes are written back without breaking the
  RPP tokenizer

### Requirement: Standard MIDI File interoperability

Wisp SHALL import and export type-1 `.mid` files with tempo meta events, track
name meta events, running status decoding and note-on/note-off pairing.

#### Scenario: SMF round trip

- **WHEN** a project with notes is exported to `.mid` and imported back
- **THEN** the note count, pitches and tempo match the source within 1 BPM

### Requirement: Ableton Live set import

Wisp SHALL import `.als` files, both gzip-compressed and plain XML, extracting
tempo, MIDI tracks with clips/notes, and audio tracks with their file paths.
Export to `.als` is explicitly rejected as import-only because a generated set
would reference devices Wisp does not model.

#### Scenario: Import a Live set

- **WHEN** a `.als` file is imported
- **THEN** the tempo becomes the project bpm
- **AND** MIDI tracks become MIDI tracks with notes and audio tracks become
  audio tracks referencing the original sample path

#### Scenario: Refuse unknown and write-only formats

- **WHEN** a file with an unsupported extension is passed to import or export
- **THEN** the call returns a descriptive error instead of guessing
- **AND** exporting to `.als` returns the import-only error
