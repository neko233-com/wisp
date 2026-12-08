# Writing a Wisp plugin

A plugin is a folder under `plugins/` with a `plugin.json`. Wisp scans that
folder at start, registers what it finds, and lists it in the Plugins panel and
in `plugin.list` over the agent bridge.

```
plugins/lofi-dust/
  plugin.json
  lofi-dust.dll          # shared library (entry)
```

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
  "entry": "lofi-dust.dll",
  "params": [
    { "id": "depth", "name": "Depth", "min": 0, "max": 1, "default": 0.5 },
    { "id": "wow", "name": "Wow", "min": 0, "max": 1, "default": 0.2, "unit": "s" }
  ]
}
```

Fields: `id` (unique, namespaced by you), `name`, `vendor`, `version`,
`description`, `api` (must be `1` when present), `kind` (`fx` today), `entry`
(shared library relative to the folder) **or** `exec` (a child-process command),
`realtime` (default `true`), and `params` (the knobs the mixers and the agent
can turn).

## Option A — shared library (fastest)

Export these symbols with C linkage. Everything is flat on purpose: no host
structs, no callbacks, no C++ objects crossing the boundary.

```c
int32_t wisp_plugin_api(void);                                  /* return 1 */
void*   wisp_plugin_create(void);                               /* instance */
void    wisp_plugin_process(void* inst, float* buf, int32_t frames, int32_t channels);
void    wisp_plugin_set_param(void* inst, const char* id, float value);
void    wisp_plugin_reset(void* inst);                          /* optional */
void    wisp_plugin_destroy(void* inst);
```

`buf` is interleaved stereo float32 in place: the plugin reads and writes it.
`frames` counts sample frames, so `buf` holds `frames * channels` floats.
`set_param` may be called from the audio thread; do not allocate or lock there.

Minimal C++ that passes audio through but honours a gain knob:

```cpp
#include <cstdint>
#include <cstring>
#include <map>

struct Inst { std::map<std::string, float> p; };

extern "C" {

int32_t wisp_plugin_api() { return 1; }
void* wisp_plugin_create() { return new Inst(); }

void wisp_plugin_process(void* raw, float* buf, int32_t frames, int32_t ch) {
  Inst* in = (Inst*)raw;
  float g = in->p.count("gain") ? in->p["gain"] : 1.0f;
  for (int32_t i = 0; i < frames * ch; i++) buf[i] *= g;
}

void wisp_plugin_set_param(void* raw, const char* id, float v) {
  ((Inst*)raw)->p[id] = v;
}

void wisp_plugin_reset(void*) {}
void wisp_plugin_destroy(void* raw) { delete (Inst*)raw; }

}
```

Build it as a DLL (`clang++ -shared -O2 lofi.cpp -o lofi.dll` with MSVC, or
`gcc -shared` on Linux/macOS) and point `entry` at the file.

## Option B — out-of-process (any language)

Set `exec` instead of `entry`. Wisp starts the command with the plugin folder as
the working directory and talks newline-delimited JSON over stdin/stdout.

```json
{ "id": "acme.py-drive", "name": "Py Drive", "api": 1, "kind": "fx",
  "exec": ["python", "main.py"],
  "params": [{ "id": "drive", "name": "Drive", "min": 0, "max": 10, "default": 3 }] }
```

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
