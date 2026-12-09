# Tasks

## 1. Site excerpts

- [x] 1.1 Transcode the three staged excerpts: 1.28 MB wav → 0.27 MB mp3 at 160k mono 48 kHz (libmp3lame), 3.84 MB → 0.82 MB.
- [x] 1.2 Point the three `data-src` values at `.mp3`; the player keeps `preload="none"`, so nothing downloads until a click.
- [x] 1.3 `tools/site.ps1 -RefreshDemos` now renders wav → `tools/clip` → ffmpeg mp3, takes `-Ffmpeg <path>`, and fails with the missing tool's name instead of silently writing wav again.
- [x] 1.4 Verify the deploy: three files answer 200 `audio/mpeg` at 281,325 B each, audit still counts 3 players.

## 2. Repository history

- [x] 2.1 `git filter-branch --prune-empty` with an index filter that drops `agent-rule/archive/*/evidence/*.wav`; the 21.79 MB of PCM that a mistaken commit pushed is gone from every ref.
- [x] 2.2 Drop `refs/original`, expire reflogs, `git gc --prune=now`: local `size-pack` 7.17 MiB → **4.13 MiB**.
- [x] 2.3 Force-push `main` (e268299 → 5d28f14). `v0.4.0` was untouched because it points at 40b79da, whose tree never held evidence wav; its three release assets are unchanged.
- [x] 2.4 Confirm `git log --all -- "agent-rule/**/*.wav"` is empty. `testdata/evidence/bounce-proof.wav` (2.30 MB) stays: no Go code reads it, but clearing it needs the tag rewritten, which risks the Release link.

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
