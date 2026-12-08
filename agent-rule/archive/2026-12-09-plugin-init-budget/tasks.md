# Tasks

## 1. Diagnosis

- [x] 1.1 Read the failing run: `--- FAIL: TestExecPluginScan (3.04s)` on `windows-latest`, message `plugin did not process audio`, while the same test passes locally in 0.4 s.
- [x] 1.2 Trace it to `execProc.Prepare`: `init` was called with a 3 s budget, shorter than a cold python start on a loaded runner. A timeout marks the child dead and kills it, so the following `Process` returns without touching the buffer.
- [x] 1.3 Confirm the real-time path is not the culprit: `process` keeps its 400 ms budget, which is ~37 buffers at 512 frames / 48 kHz.

## 2. Fix

- [x] 2.1 Raise only the `init` budget to 10 s and comment why it differs from the audio-thread budget.
- [x] 2.2 Make the failing assertion print `r.Errors()` so a future timeout names itself instead of reading as a dead plugin.

## 3. Verification

- [x] 3.1 `go test ./internal/plugins/ -run TestExecPluginScan -count=2 -v` passes twice locally (0.36 s each).
- [x] 3.2 Push and watch the real gate: CI run 48111008495 on `windows-latest` completed `success` (checks → package → CLI smoke → site audit).

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
