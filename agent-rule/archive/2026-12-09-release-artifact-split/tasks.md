# Tasks

## 1. Artefact truth

- [x] 1.1 Reproduce the bug: `build/windows-amd64/wisp.exe` reported `wisp 0.4.0` (the CLI) and the portable zip held a single 7.33 MB `wisp.exe` — the 13.80 MB GUI had been overwritten because Windows treats `Wisp.exe` and `wisp.exe` as one file.
- [x] 1.2 Move the CLI to `build/windows-amd64/cli/wisp.exe`; keep the GUI at `build/windows-amd64/Wisp.exe`.
- [x] 1.3 Make `tools/package.ps1` fail when the two binaries come out the same size, smoke-test `cli/wisp.exe version`, and write the portable zip itself (GUI, `cli/`, `plugins/`, demos).
- [x] 1.4 Point `tools/site.ps1` at `build/windows-amd64/cli/$slug.exe` for both the staged CLI download and the demo renders.

## 2. Gates

- [x] 2.1 Read the PE headers back: `Wisp.exe` = Windows GUI subsystem 13.80 MB, `cli/wisp.exe` = Windows CUI 7.33 MB, zip 9.00 MB containing both.
- [x] 2.2 Run `tools/checks.ps1` (build, cgo=0, vet, test, mygo vet) after the path change.
- [x] 2.3 Add `.github/workflows/ci.yml` (windows-latest: checks → package → CLI smoke → `node --check` → site audit → upload the zip) and `.github/workflows/release.yml` (tag `v*` or a manual tag input → same gate → `gh release upload --clobber` or `create --generate-notes`).

## 3. Publish

- [x] 3.1 Re-upload the three release assets and refresh the notes so the portable zip is described as GUI + `cli\wisp.exe` + plugins + demos.
- [x] 3.2 Re-deploy the site so `sources.json` publishes the new sizes (setup 4.58 MB, portable 9.00 MB, cli 7.33 MB).
- [x] 3.3 Render `docs/evidence/release-cli-render.wav` with the packaged CLI to prove the shipped binary still loads a demo and bounces audio.

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
