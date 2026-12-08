# Tasks

- [x] 1.1 Delete `dll_windows.go` and `dll_stub.go`; the loader has no cgo-free implementation.
- [x] 1.2 Make `Registry.Scan` reject an `entry` manifest with an error naming `CGO_ENABLED=0`, and register nothing for it.
- [x] 1.3 Add `TestSharedLibraryRejected` so the rejection cannot silently regress.
- [x] 1.4 Add `tools/checks.ps1`: exports `CGO_ENABLED=0`, fails if `go list` reports any `CgoFile`, then runs build, vet, test and `go tool mygo vet`.
- [x] 1.5 Set `CGO_ENABLED=0` in `tools/package.ps1` and point the OAR ship chain at `checks.ps1`.
- [x] 1.6 Rewrite `docs/PLUGIN.md` for the exec-only contract and update README, AGENTS.md.
- [x] 2.1 Run `pwsh tools/checks.ps1`, `pwsh tools/package.ps1`, and record both as evidence.

<!-- Edit freely. Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
