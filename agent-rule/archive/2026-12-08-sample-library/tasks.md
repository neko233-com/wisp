# Tasks

- [x] 1.1 `internal/library`: index model, `FetchIndex`, `Install` with sha256 + size cap, zip-slip guard, `Local`, `Remove`, `MB`.
- [x] 1.2 CLI: `wisp library list|index|search|get|--all|rm|path` with the documented exit codes.
- [x] 1.3 Session commands `library.list` / `library.import` so the bridge and `wisp exec` see the same library.
- [x] 1.4 App: Library tab (Tab cycles 4 views), pack list, sample list, SYNC/FOLDER/REFRESH, click-to-import, empty state.
- [x] 1.5 `tools/preview` emits `preview-library.png`.
- [x] 1.6 Create and publish `neko233-com/wisp-open-library` (public, main branch): generator, 4 CC0 packs, index.json with sha256.
- [x] 1.7 Docs: `docs/LIBRARY.md`, README section, AGENTS rule (never bundle, never submodule, never fetch at startup).
- [x] 2.1 `internal/library` tests: install, hash mismatch leaves nothing, zip slip, index search, remove guard, MB formatting.
- [x] 2.2 Real end-to-end: `library index` against GitHub, `library get --all`, import a sample, render.
- [x] 2.3 Run `pwsh tools/checks.ps1`, `pwsh tools/package.ps1`, record evidence.

<!-- Edit freely. Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
