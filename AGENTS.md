# AGENTS.md

Wisp is a Go audio workstation with a MyGo native (GPU-drawn) UI. Humans use the
window; agents use the HTTP bridge or the command box. Both paths must stay
equal: if you add a feature for one, add the command for the other.

## Boundaries

- `internal/audio`, `internal/sound`, `internal/dsp`, `internal/model`,
  `internal/plugins` never import `ui` or `mygo`. They must be usable in a
  headless test and in the audio callback.
- `internal/view` owns no document state. It reads `session.Session`, calls its
  methods, and rebuilds the whole view every frame. MyGo `ui.Element` values are
  valid for one frame only: never store one in a struct, always key list items.
- `internal/session` is the only writer of the project. Undo is a project
  snapshot: call `PushUndo` once per user intent, not once per field.
- `main.go` only assembles: registry → session → agent bridge → window.

## Platform

- Verified target is **Windows amd64** only. Never ship or test a 32-bit build
  (`GOARCH=386`); it is out of scope.
- **`CGO_ENABLED=0` is a hard rule.** No `import "C"`, no cgo dependency, no
  shared-library plugin loader. `go list -f '{{.CgoFiles}}' ./...` must stay
  empty; `tools/checks.ps1` fails the gate if it does not.
- The UI must stay platform neutral: no macOS-only chrome or window effects.
- Every child process goes through `hideWindow` (`internal/plugins/proc_*.go`).
  A spawn that can flash a console window is a bug, not a cosmetic issue.
- **`Wisp.exe` and `wisp.exe` are the same file on Windows.** The GUI is
  `Wisp.exe` (WINDOWS_GUI subsystem); the CLI is `cli/wisp.exe`
  (WINDOWS_CUI). Never build the CLI next to the GUI — it replaces the app
  silently, and a portable zip without the GUI is a dead download.
  `tools/package.ps1` fails if both binaries come out the same size.

## Surfaces

Three surfaces must stay equal: the window, the HTTP bridge, and `wisp exec`.
A new `session` command is reachable from all three automatically; a new
top-level need (open, render, convert, list) also needs a `internal/cli`
subcommand and a line in the usage text.

## Formats

All project I/O goes through `internal/formats` (`Detect`, `Import`, `Export`).
Do not add a second parser path in `session` or the CLI. Keep unsupported
exports explicit errors rather than writing a file that looks valid.

## Sample library

Samples live outside the binary: `internal/library` reads
`%AppData%\Wisp\library` and downloads packs from
`neko233-com/wisp-open-library` on demand. Never bundle samples, never add a git
submodule, never fetch anything at startup, and always verify `sha256` before
unpacking. The index is data — a bad pack must fail loudly, not corrupt a session.

## Website

`website/` is plain HTML/CSS/JS, no framework, no build step. The look follows
bowel.dev: paper background, ink type, one accent, no card borders on content,
screenshots carry the argument, sections are kicker / headline / one sentence.
The download area shows one form at a time (安装包 / 便携版 / Agent CLI) — never a
list of every file. Publish with `pwsh tools/site.ps1 -Deploy` (`cf deploy`,
never `cf pages deploy` — the CLI rejects legacy Pages). Binaries are staged from
`build/` into `website/download/` and stay out of git; `sources.json` is the
single source of version, sizes and mirrors. The three listenable excerpts are
mp3 (`-RefreshDemos`; ffmpeg is found via `-Ffmpeg`, `WISP_FFMPEG`,
`%USERPROFILE%\Tools\ffmpeg\bin`, winget links, then PATH); never re-stage them as wav.

`node tools/site-audit.mjs <url> [--width 390] [--shot out.png] [--lang en]` is
the gate for a page change: it waits for the probe and fails on a missing tab,
an empty link, a status that never settles, or any horizontal overflow. Run it
at 390, 768 and 1440. A screenshot taken at load time proves nothing.

The page is bilingual. Chinese is the markup, English lives in `website/i18n.js`;
a translated node carries `data-i18n="key"`. `--lang en` flips the page in a real
browser and fails on an empty node (missing key), Chinese left in the English
render, or a wrong `<html lang>`. Never wrap a cached `id` node inside a
translated parent — `innerHTML` rebuilds children and every cached reference goes
stale.

Metadata is part of the page: absolute OG/Twitter values (`og:image` must be a
full URL or every unfurler resolves it against its own origin),
`rel=canonical`, `SoftwareApplication` JSON-LD, `robots.txt` and `sitemap.xml`.
The audit fails when canonical is missing. Verify served files with
`curl.exe`, not `Invoke-WebRequest` — PowerShell's client gets a bot-shaped 404
from the edge while curl gets 200.

Order of a release: tag → `release.yml` builds the assets → `site.ps1 -Deploy`,
which stages those bytes so both mirrors serve one file. `/download/*` matches
only the plain path (`?cb=` 404s), so check an asset by downloading it and
comparing sha256 against the release, not by adding a cache buster. Release
notes live in `docs/release-notes/v<version>.md` and are applied with
`gh release edit v<version> --notes-file`.

## Evidence

Archived audio evidence is mono mp3 (48 kHz, 96k), not wav:
`pwsh tools/evidence-audio.ps1 -Ffmpeg <path>` transcodes and rewrites
`path` / `original_name` / `sha256` in the owning `evidence.json`. A record must
always name a file that exists. `*.wav` stays ignored for renders and site
excerpts.

## Audio rules

- Never allocate, lock, or block in `gtrack.render` / `inst.Render`.
- Parameters cross threads through `atomic` values (`*f64`, `atomic.Bool`); the
  graph rebuilds from an immutable project snapshot on `Engine.Sync`.
- Any FX must be a `plugins.Processor`: `Prepare`, `Process`, `SetParam`,
  `Reset`, `Close`. Built-ins and folder plugins use the same code path.
- Rendering is verified by `internal/audio/render_test.go`: every demo must
  produce a peak between 0.05 and 1.0. Silence in a demo means a real bug.

## Verification gate

Before saying a change is done:

```bash
pwsh tools/checks.ps1      # CGO_ENABLED=0 + build + vet + test + mygo vet
```

`go tool mygo vet` catches elements captured across frames, the most common way
to make a MyGo UI misbehave. For visual changes, regenerate the screenshots:

```bash
go run ./tools/preview     # preview.png, preview-mixer.png
```

Packaging also builds the agent CLI beside the GUI:

```bash
pwsh tools/package.ps1     # Wisp.exe + cli/wisp.exe + plugins + demos + zip + installer
```

## Plugins

`plugins/<id>/plugin.json` is the contract. Only out-of-process plugins speak
JSON lines (`docs/PLUGIN.md`); a shared-library `entry` is rejected by design
because the binary is cgo-free. A failing plugin is bypassed and logged, never
fatal. When adding a plugin kind, keep the folder scan (`Registry.Scan`) the
single discovery point.

## Style

- Small files by domain, no god package. Comments explain why, not what.
- Errors carry context (`fmt.Errorf("render %s: %w", name, err)`).
- UI colors come from `internal/view/theme.go`; do not hardcode hex outside it
  except for color chips and track colors.
- Numbers in the UI use one decimal where the value is tempo or volume.

<!-- OAR:BEGIN managed by `oar sync`; edits inside this block will be replaced -->
# OpenAgentRule

This repository uses OpenAgentRule for specification-driven development. The same managed block is written to every supported agent entry file, so Codex, Claude Code, OpenCode, WorkBuddy/CodeBuddy, Trae, Cursor, Copilot, Gemini, Windsurf, and Aider follow one rule set.

1. Read `agent-rule/project.json` to resolve the localized `specs`, `changes`, and `archive` directories. Never rename them ad hoc.
2. Default to the fast path: `oar start <change-id> --capability <name>` creates only tasks and a spec delta. Use `--full` for complex, cross-module, or high-risk work that genuinely needs proposal/design documents.
3. Write the smallest useful requirement delta. Names are merge keys; scenarios and MUST/SHALL are guidance, not a gate. Keep `stream`, `depends_on`, and `scope` explicit for parallel work, and run `oar graph` before parallel edits.
4. Claim tasks only when parallel ownership matters. After real verification, run `oar done <change-id>` to validate, complete remaining tasks, and archive in one step; use `oar validate` and `oar archive` separately when review requires checkpoints.
5. Evidence follows the domain pack: screenshots/videos/renders for visual work, logs/builds for execution proof, audio/model/document where applicable. Never invent verification. Run `oar sync --check` before handoff and preserve content outside the OAR markers.

Useful commands:

```bash
oar start <change-id> --capability <name>
oar context <change-id> --task <task-id>
oar graph --strict
oar done <change-id>
oar status
oar doctor
```
<!-- OAR:END -->

