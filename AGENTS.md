# AGENTS.md

Wisp is a Go audio workstation with a MyGo native (GPU-drawn) UI. Humans use the
window; agents use the HTTP bridge or the command box. Both paths must stay
equal: if you add a feature for one, add the command for the other.

## Boundaries

- `internal/audio`, `internal/sound`, `internal/dsp`, `internal/model`,
  `internal/plugins` never import `ui` or `mygo`. They must be usable in a
  headless test and in the audio callback.
- `internal/view` owns no document state. It reads `session.Session`, calls its
  methods, and rebuilds the whole view every frame. MyGo `ui.Element` values are
  valid for one frame only: never store one in a struct, always key list items.
- `internal/session` is the only writer of the project. Undo is a project
  snapshot: call `PushUndo` once per user intent, not once per field.
- `main.go` only assembles: registry → session → agent bridge → window.

## Audio rules

- Never allocate, lock, or block in `gtrack.render` / `inst.Render`.
- Parameters cross threads through `atomic` values (`*f64`, `atomic.Bool`); the
  graph rebuilds from an immutable project snapshot on `Engine.Sync`.
- Any FX must be a `plugins.Processor`: `Prepare`, `Process`, `SetParam`,
  `Reset`, `Close`. Built-ins and folder plugins use the same code path.
- Rendering is verified by `internal/audio/render_test.go`: every demo must
  produce a peak between 0.05 and 1.0. Silence in a demo means a real bug.

## Verification gate

Before saying a change is done:

```bash
go build ./... && go vet ./... && go test ./... && go tool mygo vet
```

`go tool mygo vet` catches elements captured across frames, the most common way
to make a MyGo UI misbehave. For visual changes, regenerate the screenshots:

```bash
go run ./tools/preview     # preview.png, preview-mixer.png
```

## Plugins

`plugins/<id>/plugin.json` is the contract. Shared libraries export the flat C
ABI in `docs/PLUGIN.md`; out-of-process plugins speak JSON lines. A failing
plugin is bypassed and logged, never fatal. When adding a plugin kind, keep the
folder scan (`Registry.Scan`) the single discovery point.

## Style

- Small files by domain, no god package. Comments explain why, not what.
- Errors carry context (`fmt.Errorf("render %s: %w", name, err)`).
- UI colors come from `internal/view/theme.go`; do not hardcode hex outside it
  except for color chips and track colors.
- Numbers in the UI use one decimal where the value is tempo or volume.
