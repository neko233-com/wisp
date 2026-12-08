# Writing a Wisp plugin

A plugin is a folder under `plugins/` with a `plugin.json`. Wisp scans that
folder at start, registers what it finds, and lists it in the Plugins panel and
in `plugin.list` over the agent bridge.

**Wisp is pure Go with `CGO_ENABLED=0`, so there is no shared-library path.**
A `.dll` / `.so` / `.dylib` entry is rejected at scan time with an explicit
error. Plugins are either built in (Go, in `internal/plugins/builtin.go`) or an
out-of-process child that speaks JSON lines — which also means a plugin can be
written in any language, crashed without taking the DAW down, and run in its own
memory space.

```
plugins/lofi-dust/
  plugin.json
  main.py               # whatever your exec command runs
```

## plugin.json

```json
{
  "id": "acme.lofi",
  "name": "Lofi Dust",
  "vendor": "ACME",
  "version": "1.0.0",
  "api": 1,
  "kind": "fx",
  "description": "Bit crush plus wow and flutter.",
  "realtime": true,
  "exec": ["python", "main.py"],
  "params": [
    { "id": "depth", "name": "Depth", "min": 0, "max": 1, "default": 0.5 },
    { "id": "wow", "name": "Wow", "min": 0, "max": 1, "default": 0.2, "unit": "s" }
  ]
}
```

Fields: `id` (unique, namespaced by you), `name`, `vendor`, `version`,
`description`, `api` (must be `1` when present), `kind` (`fx` today), `exec`
(the child-process command, required), `realtime` (default `true`), and
`params` (the knobs the mixers and the agent can turn).

An `entry` field is an error, not a fallback:

```
shared-library plugins are unsupported (Wisp builds with CGO_ENABLED=0); use "exec"
```

## The exec protocol

Wisp starts the command with the plugin folder as the working directory and
talks newline-delimited JSON over stdin/stdout. The child is started hidden —
no console window flashes on Windows.

Host to plugin:

```json
{"id":1,"method":"init","params":{"sampleRate":48000,"params":{"drive":3}}}
{"id":2,"method":"process","params":{"frames":256,"channels":2,"sampleRate":48000,"bpm":124,"audio":"<base64 float32 LE>"}}
{"id":3,"method":"reset"}
```

Plugin replies with the same `id`:

```json
{"id":2,"result":{"audio":"<base64 float32 LE, same length>"}}
```

Rules that keep the session alive:

- Reply to `init` within 3 s, to `process` within 400 ms. A late or dead plugin
  is bypassed; the host keeps playing.
- Return exactly `frames * channels` floats, little-endian float32.
- `process` may be called thousands of times a minute: keep it allocation-free
  if you can.

A working Python example lives in `examples/plugins/py-drive/`.

## Why no shared library

- `CGO_ENABLED=0` is a project rule, not a build flag of convenience: it keeps
  the binary static, cross-compilable, and free of a loader that can crash the
  audio thread.
- A C ABI would pin the plugin to a Go runtime layout and to one OS at a time.
- A foreign call in the audio callback is an allocation and a lock away from a
  dropout. A child process costs a pipe and cannot corrupt the host.

## Testing a plugin without the UI

```bash
# 1. build/copy it into plugins/<your-plugin>/
go run .        # Wisp logs load errors in the status bar and Agent console
```

From an agent or a terminal, ask the bridge what loaded:

```bash
curl -H "Authorization: Bearer $TOKEN" $URL/exec \
  -d '{"cmd":"plugin.list"}'
```

Then put it on a track and render:

```bash
curl -H "Authorization: Bearer $TOKEN" $URL/exec \
  -d '{"cmd":"fx.add","args":{"target":"master","plugin":"acme.lofi"}}'
```

Or entirely headless:

```bash
wisp plugins
wisp exec song.wisp fx.add --arg target=master --arg plugin=acme.lofi --save
wisp render song.wisp -o out.wav
```
