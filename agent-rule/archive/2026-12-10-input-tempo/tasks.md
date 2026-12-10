# Tasks

- [x] 1.1 WSOLA stretcher and resampling pitch shifter in `internal/dsp`, pure Go.
- [x] 1.2 `Clip.Stretch` / `Clip.Pitch` in the model; transform cache and signature in the engine.
- [x] 1.3 `Metronome` project field; click generator and beat scheduling in the graph, never in `RenderOffline`.
- [x] 2.1 `audio.Input` (waveIn) with a stub for other platforms and a named no-device error.
- [x] 2.2 `audio.MIDIInput` (midiIn) with a stub, message parser and callback lifetime that survives GC.
- [x] 2.3 `Session.RecordStart/Stop`: armed track, playhead-anchored take, wav in `recordings/`, one undo.
- [x] 2.4 MIDI monitoring and overdub into a clip, plus `midi.feed` for agents and tests.
- [x] 3.1 Commands: `record.start/stop`, `midi.feed`, `clip.stretch`, `clip.pitch`, `metronome`, `input.list`.
- [x] 3.2 CLI: `wisp input list [--json]`, usage text; UI: record / metronome buttons, R and M keys, clip stretch fields.
- [x] 3.3 Tests: stretch frequency and length, pitch, metronome in playback and not in render, record take placement, MIDI feed.
- [x] 3.4 `pwsh tools/checks.ps1` clean; preview screenshots regenerated.
- [x] 4.1 Docs: README, release notes 0.4.4.
