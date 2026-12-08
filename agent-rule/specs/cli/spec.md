# cli Specification

## Purpose

cli behavior and requirements.

## Requirements

### Requirement: Agent-first command line

Wisp SHALL ship a `wisp` command that performs every project operation an
agent needs without opening the GUI: create, list demos, inspect state, run
session commands, bounce audio, import audio, convert between project formats,
and enumerate installed plugins.

Every subcommand MUST be usable from a headless shell, MUST print human text
by default, and MUST print machine JSON where the command has structured
output (`state`, `plugins --json`).

#### Scenario: Inspect and edit a project headlessly

- **WHEN** an agent runs `wisp state song.wisp`
- **THEN** the command prints the project as JSON including bpm, tracks, clips
  and fx
- **AND** `wisp exec song.wisp bpm.set --arg bpm=140 --save` persists the change
  so a following `wisp state` reports 140

#### Scenario: Bounce without the UI

- **WHEN** an agent runs `wisp render song.wisp -o out.wav`
- **THEN** a RIFF/WAVE file is written with audible content
- **AND** the command prints `rendered <path>  <seconds>  <size in MB, 2dp>`
- **AND** the process exits 0

#### Scenario: Exit codes stay scriptable

- **WHEN** the command is unknown
- **THEN** the exit code is 2
- **AND** when a required file is missing the exit code is 1

### Requirement: Format conversion entry point

`wisp convert <in> <out>` SHALL convert between `.wisp`, `.rpp` and `.mid`
projects and SHALL bounce to `.wav`, so an agent can move a project between
DAWs from a script.

#### Scenario: Reaper project becomes a Wisp project

- **WHEN** an agent runs `wisp convert song.rpp song.wisp`
- **THEN** the resulting project keeps track names, tempo and note content
- **AND** a later `wisp state` sees the imported tracks
