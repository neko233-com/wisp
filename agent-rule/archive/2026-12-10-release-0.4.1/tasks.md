# Tasks

## 1. One version source

- [x] 1.1 `internal/cli.Version` becomes a `var` defaulting to `0.0.0-dev`; `tools/package.ps1` stamps it from `mygo.json` with `-X github.com/neko233-com/wisp/internal/cli.Version`.
- [x] 1.2 `package.ps1` asserts the built CLI answers with the version it claims, so a lost ldflags stamp fails the build instead of shipping a lie.
- [x] 1.3 Bump `mygo.json` to 0.4.1 and follow it in README (title, release link, evidence line) and `website/i18n.js`.

## 2. Mirror URLs follow the version

- [x] 2.1 `tools/site.ps1` rewrote relative sources but left absolute `releases/download/v0.4.0/...` untouched, so the GitHub mirror handed out the previous release. Release URLs now take the same `-replace`, tag and asset name together.
- [x] 2.2 `sources.json` after deploy names `v0.4.1/wisp-setup-0.4.1-amd64.exe`, `v0.4.1/wisp-0.4.1-win64-portable.zip`, `v0.4.1/wisp.exe`; `index.html` carries `0.4.1` in brand, OG/Twitter, JSON-LD and both primary buttons.

## 3. No tracked wav left

- [x] 3.1 `testdata/evidence/bounce-proof.wav` (2.30 MB) removed: only its `.wisp` project remains and nothing in Go reads the render. `git ls-files "*.wav"` is now 0.

## 4. Ship

- [x] 4.1 `tools/checks.ps1` clean (cgo=0, build, vet, test, mygo vet).
- [x] 4.2 `tools/package.ps1` produces `Wisp.exe` 13.80 MB, `cli/wisp.exe` 7.33 MB, portable zip 9.00 MB, setup 4.58 MB; CLI prints `wisp 0.4.1`.
- [x] 4.3 `tools/site.ps1 -Deploy` publishes 0.4.1 with staged assets and corrected mirror URLs.
- [x] 4.4 Tag `v0.4.1`, push, let `.github/workflows/release.yml` build and publish the release (run 48347413544, success), then reconcile `sources.json` sizes with the real assets.

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
