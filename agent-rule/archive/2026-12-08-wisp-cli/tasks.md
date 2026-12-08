# Tasks

## 0. Coordination

- [x] 0.1 Read `oar graph` and confirm this change's scope does not overlap another active change.
- [x] 0.2 Confirm every dependency is archived before merging spec deltas.

## 1. Specification

- [x] 1.1 Review the current capability spec and define testable requirements.
- [x] 1.2 Complete proposal, design, impact, and verification plan.

## 2. Implementation

- [x] 2.1 Add `cmd/wisp` entry point and `internal/cli` dispatcher with version, help, new, demo, state, exec, render, import, convert, plugins.
- [x] 2.2 Route `exec` through `session.ExecLocal` with `--arg k=v` / `--args json` coercion and optional `--save`.
- [x] 2.3 Render synchronously in `render` and report seconds plus size in MB to two decimals.
- [x] 2.4 Convert through `internal/formats` and bounce `.wav` output.

## 3. Verification and handoff

- [x] 3.1 Add `internal/cli/cli_test.go` covering version/help, demo listing, convert → state → exec → render, plugin listing and exit codes.
- [x] 3.2 Run `go build ./...`, `go vet ./...`, `go test ./...` and record results as evidence.
- [x] 3.3 Document the CLI in README and keep the usage text in `cli.Run` as the source of truth.

<!-- Task IDs are stable. `oar claim` stores leases separately; checkboxes remain the completion record. -->
