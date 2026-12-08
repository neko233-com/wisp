# plugins Specification Delta

## ADDED Requirements

### Requirement: Startup budget is separate from the real-time budget

An exec plugin's `init` call SHALL be given a budget that tolerates a cold
interpreter start (10 s), because it runs off the audio thread and once per
load. The per-buffer `process` call SHALL keep its short real-time budget
(400 ms, ~37 buffers at 512 frames / 48 kHz). A single timeout constant MUST
NOT serve both.

#### Scenario: Slow runner still loads the plugin

- **WHEN** `Prepare` runs on a loaded CI runner where python needs seconds to
  start
- **THEN** the child is still alive after `init`
- **AND** the first `Process` call returns processed audio rather than silence

#### Scenario: A hung plugin is still dropped

- **WHEN** `process` exceeds its 400 ms budget or the child dies
- **THEN** the plugin is marked dead and bypassed
- **AND** the host keeps running

### Requirement: Failures name themselves

A plugin test that observes no processed audio SHALL report the registry errors
it collected, so a timeout is distinguishable from a plugin that never
registered.

#### Scenario: Assertion carries the cause

- **WHEN** `TestExecPluginScan` finds the buffer unchanged
- **THEN** the failure message includes `registry errors=...`
