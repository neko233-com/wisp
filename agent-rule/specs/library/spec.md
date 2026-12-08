# library Specification

## Purpose

library behavior and requirements.

## Requirements

### Requirement: Samples live outside the binary

The sample library SHALL be a separate public repository
(`neko233-com/wisp-open-library`), installed on demand into
`%AppData%\Wisp\library`. Wisp MUST NOT bundle samples, MUST NOT reference the
library as a git submodule, and MUST NOT touch the network at startup.

#### Scenario: Fresh install is empty and quiet

- **WHEN** the app starts with no library folder
- **THEN** no request is made to GitHub
- **AND** the Library tab explains the model and points at `wisp library index`

#### Scenario: Folder and repo are overridable

- **WHEN** `WISP_LIBRARY_DIR` or `WISP_LIBRARY_REPO` is set
- **THEN** scanning and fetching use those values instead of the defaults

### Requirement: Downloads are verified and contained

A pack download SHALL be capped at 256 MB, verified against the `sha256` in the
index before extraction, and extracted without allowing an entry to escape the
pack folder. A failure SHALL leave no partial folder.

#### Scenario: Hash mismatch

- **WHEN** the downloaded bytes do not match `sha256`
- **THEN** install returns an error
- **AND** `%AppData%\Wisp\library\<id>` does not exist

#### Scenario: Zip slip

- **WHEN** a zip contains `../outside.wav`
- **THEN** extraction fails and nothing is written outside the pack folder

### Requirement: Library is reachable from all three surfaces

Browsing, installing and using packs SHALL be available from the CLI, the app and
the agent bridge, and all of them SHALL go through `internal/library`.

#### Scenario: CLI

- **WHEN** an agent runs `wisp library index`, `get <id>`, `get --all`, `list`,
  `search <q>`, `rm <id>` or `path`
- **THEN** each prints a human result and exits 0/1/2 like the rest of the CLI
- **AND** sizes print in MB with two decimals

#### Scenario: App and bridge

- **WHEN** the Library tab is opened
- **THEN** installed packs and their samples are listed from disk
- **AND** SYNC installs missing packs off the UI thread
- **AND** clicking a sample adds it as an audio clip through `ImportAudio`
- **AND** `library.list` / `library.import` behave the same over the bridge

### Requirement: Volume reporting is consistent

Library sizes SHALL use the project's MB rule: two decimals, and never `0.00 MB`
for a non-empty pack.
