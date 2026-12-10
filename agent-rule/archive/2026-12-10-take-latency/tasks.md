# Tasks

- [x] 1.1 Latency offset in devices.json (ms), applied as a take-start shift; audio only, length unchanged.
- [x] 1.2 Per-take device override on record.start that never writes back to the machine settings.
- [x] 1.3 Count-in countdown: session exposes remaining/total beats; LCD shows it.
- [x] 1.4 `input.use --arg latency=N`, `wisp input list` prints the offset; UI stepper in INPUT.
- [x] 2.1 Tests: 20 ms lands at 7.96, zero is exactly the playhead, override not persisted, countdown hits zero.
- [x] 2.2 `pwsh tools/checks.ps1` clean; preview regenerated.
- [x] 3.1 Docs: README, release notes; commit and push.
