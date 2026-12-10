# release Specification Delta

## ADDED Requirements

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
