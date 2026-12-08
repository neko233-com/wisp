# release Specification Delta

## ADDED Requirements

### Requirement: Wisp 0.4.0 is a shippable build

Version 0.4.0 SHALL be reproducible from a clean checkout on Windows amd64 with
one command chain, and MUST NOT depend on a 32-bit build.

#### Scenario: One chain proves the release

- **WHEN** `oar ship release-0.4.0` runs
- **THEN** the build, test, vet and package steps all pass
- **AND** `build/windows-amd64` contains `Wisp.exe`, `wisp.exe`, the example
  plugins and the demo projects

#### Scenario: Docs match the binary

- **WHEN** a new user opens README.md
- **THEN** the version, the CLI surface, the supported formats and the platform
  limits (Windows amd64 only, no 32-bit, waveOut latency) are stated

#### Scenario: Agent rules stay in sync

- **WHEN** `oar sync --check` and `oar doctor` run
- **THEN** all ten agent entry files are current and no drift is reported
