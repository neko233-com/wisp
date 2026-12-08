# Tasks

## 0. Coordination

- [x] 0.1 Read `oar graph` and confirm this change's scope does not overlap another active change.
- [x] 0.2 Confirm every dependency is archived before merging spec deltas.

## 1. Specification

- [x] 1.1 Review the current capability spec and define testable requirements.
- [x] 1.2 Complete proposal, design, impact, and verification plan.

## 2. Implementation

- [x] 2.1 Replace the neon palette in `internal/view/theme.go` with the neutral Logic-style greys, one blue accent, amber/red/green only for state, and LCD colours.
- [x] 2.2 Rebuild the transport bar: round transport pucks, dark LCD with bar|beat|tick and min:sec, tempo stepper, master meter, LOOP/RENDER.
- [x] 2.3 Rework track headers: alternating stripes, full-height colour strip, name/subtitle, 30×20 M/S chips, fader read-out.
- [x] 2.4 Rework clip drawing: 6 px radius, tinted header band clipped to the clip, accent outline when selected.
- [x] 2.5 Rework mixer strips: recessed fader slot with 0/-6/-12/-24 dB marks, capsule knob, twin meters on the right rail, FX chain label.
- [x] 2.6 Rebuild the master strip meters at 10 px with the same recessed slot.

## 3. Verification and handoff

- [x] 3.1 Run `go tool mygo vet` (clean) and regenerate `preview.png` and `preview-mixer.png`.
- [x] 3.2 Record both screenshots as evidence.
- [x] 3.3 Confirm the palette is platform neutral and note Windows amd64 as the verified target in README.

<!-- Task IDs are stable. `oar claim` stores leases separately; checkboxes remain the completion record. -->
