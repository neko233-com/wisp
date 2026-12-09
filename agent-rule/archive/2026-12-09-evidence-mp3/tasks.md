# Tasks

## 1. Measure

- [x] 1.1 Count what the archive actually costs: 13 `evidence/*.wav` at 23.07 MB, of which 21.79 MB had briefly entered git history and 10 files were never tracked at all.
- [x] 1.2 Decide the bar: evidence has to be auditable, not mastering grade — mono 96k mp3 at the same 48 kHz keeps the audible proof at 1/14 the size.

## 2. Transcode

- [x] 2.1 Add `tools/evidence-audio.ps1`: one ffmpeg pass per wav, then rewrite `path`, `original_name` and `sha256` in the owning `evidence.json` so the record points at the file that exists; `-WhatIf` lists the plan.
- [x] 2.2 Run it over `agent-rule/archive`: 23.07 MB → 1.61 MB, 13 files, 0 wav left.
- [x] 2.3 `git ls-files` after the commit: tracked wav = 0, tracked mp3 = 13.

## 3. Rules

- [x] 3.1 Drop the wav exception from `.gitignore` and state the mp3 policy where the ignore rule used to be.
- [x] 3.2 Keep the deleted `docs/evidence/release-cli-render.wav` out of the tree — its archived mp3 copy is the evidence that survived.

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
