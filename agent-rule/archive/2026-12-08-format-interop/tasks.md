# Tasks

## 0. Coordination

- [x] 0.1 Read `oar graph` and confirm this change's scope does not overlap another active change.
- [x] 0.2 Confirm every dependency is archived before merging spec deltas.

## 1. Specification

- [x] 1.1 Review the current capability spec and define testable requirements.
- [x] 1.2 Complete proposal, design, impact, and verification plan.

## 2. Implementation

- [x] 2.1 Add `internal/formats` with `Detect`, `Import`, `Export` and a `Supported` extension list.
- [x] 2.2 Implement RPP parse/write: quoted tokens, TEMPO, TRACK, ITEM, MIDI source events, WAVE file refs.
- [x] 2.3 Implement SMF read/write with varint, running status, meta 0x51 tempo and note pairing.
- [x] 2.4 Implement ALS import for gzip and plain XML, tolerating invalid UTF-8 in device sections.
- [x] 2.5 Wire `session.Open`, `session.OpenProject` and `session.DetectForeign` to the formats package.
- [x] 2.6 Reject `.als` export with an explicit import-only error.

## 3. Verification and handoff

- [x] 3.1 Add `internal/formats/formats_test.go` with RPP import, RPP round trip, SMF round trip, ALS import and unsupported-format cases.
- [x] 3.2 Run `go test ./internal/formats/ -v` and record the pass output as evidence.
- [x] 3.3 Document supported formats and the import-only rule in README and `docs/FORMATS.md`.

<!-- Task IDs are stable. `oar claim` stores leases separately; checkboxes remain the completion record. -->
