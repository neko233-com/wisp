# release Specification

## Purpose

release behavior and requirements.

## Requirements

### Requirement: Observable outcome

The change MUST describe a verifiable outcome for release.

#### Scenario: Primary success path

- **WHEN** the documented trigger occurs
- **THEN** the expected observable result happens

<!-- For an existing requirement, move it to MODIFIED with the same name.
     For a small fix, delete unused sections and keep only the changed requirement.
     Names are the merge key; scenarios and MUST/SHALL are review guidance. -->

### Requirement: Distinct GUI and CLI binaries

A Windows build SHALL produce exactly two executables with distinct roles:
`Wisp.exe` (Windows GUI subsystem, the application) and `cli/wisp.exe`
(Windows CUI subsystem, the agent CLI). They MUST NOT share a path, because
Windows filenames are case-insensitive and `wisp.exe` silently replaces
`Wisp.exe`.

#### Scenario: Packaging refuses a clobbered GUI

- **WHEN** `tools/package.ps1` builds both binaries and they end up the same
  size
- **THEN** the script exits non-zero with a message naming the overwrite
- **AND** no portable zip is written

#### Scenario: Shipped binaries report their own role

- **WHEN** the PE optional header of `build/windows-amd64/Wisp.exe` is read
- **THEN** the subsystem is `WINDOWS_GUI` (2)
- **AND** `build/windows-amd64/cli/wisp.exe` reports `WINDOWS_CUI` (3) and
  `wisp version` prints `wisp 0.4.0`

### Requirement: Portable zip is a complete install

`build/wisp-<version>-win64-portable.zip` SHALL contain the GUI, `cli/wisp.exe`,
`plugins/` and the three demo projects. A zip that opens without the GUI is a
broken download.

#### Scenario: Unzip and run

- **WHEN** a user extracts the portable zip anywhere
- **THEN** `Wisp.exe` launches the window
- **AND** `cli\wisp.exe version` works from the same directory
- **AND** the archive contains plugin manifests and the three demo projects

### Requirement: Release assets match the local build

Publishing SHALL upload the GUI/CLI split artefacts, and the website manifest
SHALL report the same sizes as the uploaded files.

#### Scenario: Sizes agree across surfaces

- **WHEN** the release is uploaded and the site deployed
- **THEN** `gh release view` reports setup 4,798,174 B, portable 9,435,454 B and
  CLI 7,689,216 B
- **AND** `website/sources.json` reports 4.58 MB / 9.00 MB / 7.33 MB

### Requirement: CI runs the release gate

A push to `main` SHALL run the same checks a release does, and a `v*` tag SHALL
be able to publish without a local Windows shell.

#### Scenario: Tag publishes

- **WHEN** a `v*` tag is pushed or the release workflow is dispatched with a tag
- **THEN** checks and packaging run on `windows-latest`
- **AND** the zip, installer and CLI are uploaded to that tag, replacing
  existing assets when the release already exists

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

### Requirement: A release tag names the tree it was built from

`v<version>` MUST point at a commit that carries the tooling that produced the
published assets — not an earlier commit fixed afterwards. When the tag is moved
for docs-only work the assets MUST NOT be rebuilt, because the digests in the
release notes describe the published bytes and a rebuild would invalidate them.

#### Scenario: Tooling fixed after the first publish

- **WHEN** the release script gains a fix after `v0.4.1` was first published
- **THEN** the tag is moved onto that fix and the release is rebuilt once
- **AND** `docs/release-notes/v0.4.1.md` digests match the uploaded assets
- **AND** a later tag move that only adds docs does not rebuild, and the duplicate
  workflow run it triggers is cancelled before it uploads

### Requirement: Release notes are written, not generated

Every release MUST carry a `docs/release-notes/v<version>.md` applied with
`gh release edit --notes-file`. `--generate-notes` alone is only a changelog
link and does not tell a visitor what changed or how to verify a download.

#### Scenario: Open the release page

- **WHEN** a visitor opens `releases/tag/v0.4.1`
- **THEN** the body names what changed and lists each asset with its size and sha256

### Requirement: The portable zip rebuilds to the same bytes

Two `tools/package.ps1` runs on one toolchain MUST produce an identical zip. The
archive is written entry by entry, sorted, with a fixed timestamp; CI builds it
twice and fails on any difference. A checksum is only meaningful for bytes that a
rebuild can reproduce.

#### Scenario: CI packages twice

- **WHEN** `ci.yml` runs `tools/package.ps1` a second time
- **THEN** the zip hash and the CLI hash are unchanged
- **AND** a difference fails the job with both hashes named

### Requirement: Every download has a published checksum

`SHA256SUMS` MUST ship as a release asset naming the three download assets, the
site MUST print the hash of the form currently selected, and both mirrors MUST
serve the identical bytes so one hash covers both.

#### Scenario: Verify a download

- **WHEN** a visitor downloads the installer from either mirror
- **THEN** the file's sha256 equals the line `SHA256SUMS` carries for that name
- **AND** equals the value under the download button

### Requirement: A hash never overclaims

Release notes MUST state what a checksum covers — the published bytes — and MUST
not claim that a rebuild on another toolchain lands on the same hash. The
installer is not reproducible: NSIS embeds a timestamp.

#### Scenario: Read the notes

- **WHEN** the 0.4.2 notes list the assets
- **THEN** the installer is marked as differing on rebuild
- **AND** the notes point at `SHA256SUMS` as the thing to check
