# ui Specification

## Purpose

ui behavior and requirements.

## Requirements

### Requirement: Logic-style studio surface

The arrange and mixer views SHALL adopt the restrained neutral palette of a
Logic Pro session rather than a neon dashboard: charcoal panels, one blue
selection accent, quiet grid lines, and colour reserved for track strips,
meters and clips.

The UI MUST stay platform neutral: no macOS-only chrome, no window effects that
only exist on one OS, and it MUST render identically through MyGo's GPU painter
on Windows.

#### Scenario: Transport reads like a control surface

- **WHEN** the arrange view is drawn
- **THEN** the top bar shows round transport pucks (return, stop, play/pause,
  loop), a dark LCD with `bar beat tick` and min:sec, a tempo stepper, the
  master meter, and LOOP/RENDER buttons
- **AND** the play puck lights the accent colour while transport is running

#### Scenario: Tracks stay scannable

- **WHEN** a project has several tracks
- **THEN** each track header stripes alternating rows, carries a full-height
  colour strip, a name, an instrument subtitle, M/S chips and a fader
  position read-out
- **AND** the selected track is filled with the raised panel colour

### Requirement: Mixer with readable gain staging

The mixer SHALL draw each channel as a strip with name, instrument, dB read-out,
pan slider, a fader with 0/-6/-12/-24 dB marks, twin stereo meters on the right
rail, the FX chain label and M/S chips.

#### Scenario: Fader and meters agree

- **WHEN** a channel plays audio
- **THEN** the meter fill height follows the engine level while the fader knob
  position follows the stored volume
- **AND** the master strip keeps its own meters and FX chain

### Requirement: Windows amd64 is the verified target

The UI MUST build and be verified on Windows amd64 only; a 32-bit build is out
of scope and unsupported.

#### Scenario: Verified platform

- **WHEN** `go tool mygo vet` and the preview generator run on Windows amd64
- **THEN** both succeed and `preview.png` / `preview-mixer.png` are regenerated
