# plugins Specification

## Purpose

plugins behavior and requirements.

## Requirements

### Requirement: Host stays free of cgo

Wisp SHALL build with `CGO_ENABLED=0` on every target. No `import "C"`, no
dependency that requires a C toolchain, and no shared-library loading path may
exist in the plugin host.

#### Scenario: The gate proves it

- **WHEN** `pwsh tools/checks.ps1` runs
- **THEN** it exports `CGO_ENABLED=0`
- **AND** `go list -f '{{.CgoFiles}}' ./...` reports nothing
- **AND** build, vet, test and `go tool mygo vet` all pass

#### Scenario: The GUI still packages

- **WHEN** `go tool mygo build` runs with `CGO_ENABLED=0`
- **THEN** `Wisp.exe` and the installer are produced as usual

### Requirement: Shared-library manifests are rejected, not half-loaded

A `plugin.json` that declares a shared library (`entry`) SHALL fail the scan
with an error that names the cause, and the plugin SHALL NOT appear in the
registry or in `wisp plugins`.

#### Scenario: A .dll manifest

- **WHEN** a folder contains `{"id":"acme.lofi", "entry":"lofi.dll"}`
- **THEN** the registry records one load error mentioning `CGO_ENABLED=0`
- **AND** `wisp plugins` does not list `acme.lofi`

### Requirement: Only exec plugins ship

The documented plugin contract SHALL be the out-of-process JSON-lines protocol;
the docs SHALL NOT describe a C ABI that the host cannot load.

#### Scenario: Docs match the loader

- **WHEN** `docs/PLUGIN.md` is read
- **THEN** it documents `exec`, the manifest fields, and the timeout rules
- **AND** it explains why shared libraries are refused
