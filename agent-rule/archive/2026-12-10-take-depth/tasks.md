# Tasks

- [x] 1.1 Remember the chosen capture/MIDI device in `%AppData%\Wisp\devices.json`; fall back when it is gone.
- [x] 1.2 Count-in: roll from `startBeat - bars*num`, drop every frame and note before the playhead.
- [x] 1.3 Input monitoring: a small ring the audio thread drains, off by default, off when the take closes; peak exposed for a meter.
- [x] 1.4 Loop wrap resets the click in flight.
- [x] 2.1 Commands: `record.start --arg countin=N`, `input.use`, `monitor`, `input.level`; state exposes device, monitor, count-in.
- [x] 2.2 CLI: `wisp input list` marks the selected device; `wisp exec` reaches the new commands.
- [x] 2.3 UI: INPUT block in the track panel — device picker, monitor switch, count-in, live input meter.
- [x] 3.1 Tests: device fallback, count-in frame trim, count-in note trim, monitor audible then off, loop-wrap click reset.
- [x] 3.2 `pwsh tools/checks.ps1` clean; preview regenerated.
- [x] 4.1 Docs: README, release notes 0.4.4 update; commit and push.
