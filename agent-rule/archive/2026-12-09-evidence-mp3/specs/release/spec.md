# release Specification Delta

## ADDED Requirements

### Requirement: Audio evidence is stored compressed

Archived OAR audio evidence SHALL be mono mp3 (48 kHz, 96k) rather than PCM wav,
because proof has to be auditable, not mastering grade. A 14 s excerpt MUST cost
roughly 0.1–0.2 MB, not 1.3–2.2 MB.

#### Scenario: Archive stays small

- **WHEN** every archived change's audio evidence is transcoded
- **THEN** 13 files shrink from 23.07 MB to 1.61 MB
- **AND** no `evidence/*.wav` remains tracked

### Requirement: The record points at the file that exists

Transcoding SHALL rewrite `path`, `original_name` and `sha256` in the owning
`evidence.json` in the same step, so a record can never cite a name the
filesystem no longer has.

#### Scenario: Transcode then verify

- **WHEN** `tools/evidence-audio.ps1` finishes a change
- **THEN** every `items[].path` resolves to a file on disk
- **AND** `sha256` matches that file
- **AND** `git ls-files` shows the mp3, not the wav
