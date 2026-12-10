# Tasks

- [x] 1.1 Punch: from/to beats on record.start, frames outside the range dropped as they arrive, clip starts at `from`.
- [x] 1.2 Punch range that misses the take fails with a named error, no empty clip.
- [x] 1.3 Loop recording: each wrap lands a pass as its own clip and wav, next pass starts at the loop start.
- [x] 1.4 One undo covers the whole performance, however many passes it has.
- [x] 2.1 Engine reports the output queue (waveOutGetPosition) so the latency field has a measured neighbour.
- [x] 2.2 Commands + UI: `record.start --arg from= --arg to=`, inspector shows OUT ms.
- [x] 3.1 Tests: punch trims both ends and misses, loop wrap yields two clips, undo is one entry.
- [x] 3.2 `pwsh tools/checks.ps1` clean; preview regenerated; evidence added.
- [x] 4.1 Docs: README, release notes 0.4.4; commit, push, package and publish.
