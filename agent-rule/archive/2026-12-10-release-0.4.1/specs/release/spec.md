# release Specification Delta

## ADDED Requirements

### Requirement: One version source

`mygo.json` SHALL be the only place a release number is written. The GUI and the
CLI MUST both build with `internal/cli.Version` stamped from it, and packaging
MUST fail when the built CLI answers with any other version.

#### Scenario: Bump without touching Go

- **WHEN** `mygo.json` says 0.4.1 and `tools/package.ps1` runs
- **THEN** `cli/wisp.exe version` prints `wisp 0.4.1`
- **AND** a missing ldflags stamp aborts the package instead of shipping `0.0.0-dev`

### Requirement: Download mirrors name the current release

Every source in `sources.json` MUST resolve to a file that exists for the version
being published — relative paths under `/download/` and absolute GitHub release
URLs alike. A tag or asset left on the previous version is a release bug.

#### Scenario: Deploy after a bump

- **WHEN** `tools/site.ps1 -Deploy` runs with 0.4.1 staged
- **THEN** the GitHub sources read `releases/download/v0.4.1/<0.4.1 asset>`
- **AND** the page, JSON-LD and both primary buttons carry 0.4.1

### Requirement: No audio evidence in PCM

The repository MUST NOT track `*.wav`. Renders and excerpts are mp3; a test
fixture keeps its `.wisp` project, not its render.

#### Scenario: Fresh clone

- **WHEN** `git ls-files "*.wav"` runs
- **THEN** it prints nothing
