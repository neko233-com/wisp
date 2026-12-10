# Tasks

## 1. Deterministic packaging

- [x] 1.1 `Compress-Archive` stamped every entry's mtime, so the portable zip changed each build and no checksum could be re-derived. `tools/package.ps1` now writes the archive entry by entry, sorted by name, with a fixed 1980-01-01 timestamp. Two local builds produced `7d7df723…` twice.
- [x] 1.2 CI builds the package twice and fails if the zip or the CLI differs; run `48456201724` passed the step "Portable zip is reproducible".
- [x] 1.3 CLI and GUI hashes are identical across rebuilds (`-trimpath`, no timestamps). Across machines the toolchain decides, so the notes say a published hash describes the bytes `SHA256SUMS` carries, not a rebuild elsewhere.

## 2. Checksums travel with the download

- [x] 2.1 `package.ps1` writes `build/SHA256SUMS` with the published asset names (the CLI ships as `wisp.exe`, not `cli\wisp.exe`); `release.yml` uploads it as a fourth asset.
- [x] 2.2 `site.ps1` records each staged file's `sha256` in `sources.json`; `app.js` prints it under both download areas (`#dl-hash`, `#dl-hash-2`), `.hash` wraps instead of widening the column.
- [x] 2.3 CDN and release share one hash per file: setup `1c881c5b…`, zip `1cbd7ed9…`, CLI `17a2b3a9…`; `/download/SHA256SUMS` answers 200 at 267 B.

## 3. One bump, everything follows

- [x] 3.1 `mygo.json` 0.4.2 → CLI stamped 0.4.2, `site.ps1` rewrote `index.html` (11 occurrences) and `website/i18n.js` from the previous version, and `sources.json` moved to the new asset names and GitHub tag.
- [x] 3.2 `release.yml` prefers `docs/release-notes/v<version>.md` over `--generate-notes`, and re-running the workflow edits an existing release's body.
- [x] 3.3 v0.4.2 published (run `48454994667`, success) with four assets; notes applied with `gh release edit --notes-file`.

## 4. Verify

- [x] 4.1 Site audit 390 / 768 / 1440 and `--lang en` all OK, overflow -15, no empty i18n node.
- [x] 4.2 `node --check website/app.js` clean; page, `sources.json`, three assets and `SHA256SUMS` answer 200.
- [x] 4.3 `tools/checks.ps1` clean before packaging (cgo=0, build, vet, test, mygo vet).

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
