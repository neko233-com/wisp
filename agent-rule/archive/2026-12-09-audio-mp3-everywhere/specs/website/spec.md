# website Specification Delta

## ADDED Requirements

### Requirement: Demo excerpts ship as mp3

The three listenable excerpts SHALL be mono mp3 at 160k / 48 kHz, one per demo,
each under 0.30 MB. The player MUST keep `preload="none"` so a visitor downloads
nothing until a click.

#### Scenario: Click a demo

- **WHEN** a visitor presses play on Neon Drive
- **THEN** `/assets/demo-neon-drive.mp3` returns 200 `audio/mpeg` at ~281 KB
- **AND** the player shows progress and time from the same single audio element

### Requirement: Rebuilding excerpts needs ffmpeg and says so

`tools/site.ps1 -RefreshDemos` SHALL render with the shipped CLI, cut with
`tools/clip`, then encode mp3 through ffmpeg named by `-Ffmpeg`. When ffmpeg or
go is missing the script MUST fail with that tool's name rather than writing wav.

#### Scenario: ffmpeg absent

- **WHEN** `-RefreshDemos` runs without ffmpeg on PATH and no `-Ffmpeg`
- **THEN** the script exits non-zero naming ffmpeg
- **AND** no wav is left in `website/assets`

### Requirement: No PCM audio in repository history

No ref SHALL carry `agent-rule/archive/**/evidence/*.wav`. Evidence audio is mp3;
the repository may keep a test fixture wav only under `testdata/`.

#### Scenario: Clone stays small

- **WHEN** the history is scanned for evidence wav files
- **THEN** nothing matches
- **AND** `git count-objects -vH` reports a pack well under 5 MiB
