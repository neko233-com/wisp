# Wisp

Agent-native audio workstation. Go engine, MyGo native GPU UI, everything in one
binary. Reaper is the bar: a real arrangement timeline, MIDI, mixing, a plugin
folder, and offline render — but every one of those actions is also a command an
agent can call, and every change an agent makes lands in the same undo history a
human uses.

![Wisp](preview.png)

## What is here

- **Arrange** — bar/beat ruler, clips with MIDI previews and waveforms, drag
  clips, drag the playhead, loop region, per-track meters.
- **Mixer** — channel strips with real signal meters, pan, fader, mute/solo, FX
  chain counts, master strip with live L/R.
- **Piano roll** — click to add notes, drag to move, quantize, delete.
- **Engine** — 48 kHz float graph, polyphonic synth and GM drum kit, biquad EQ,
  compressor, limiter, tape, chorus, delay, Freeverb, per-track and master FX,
  buses, automation, 24-bit WAV render.
- **Plugins** — a folder scan at start: `plugins/<id>/plugin.json` with a shared
  library (C ABI) or an out-of-process process (JSON lines). The seven built-in
  effects go through the same interface, so a folder plugin is not a second-class
  citizen. See [docs/PLUGIN.md](docs/PLUGIN.md).
- **Agent bridge** — a loopback HTTP server with a bearer token, written to
  `%AppData%\Wisp\agent.json`, exposing `/state`, `/exec`, `/openapi.json`. The
  same command surface is in the UI's command box (⌘K).
- **Demos** — `Neon Drive` (synthwave, 124 BPM), `Berlin Deep` (techno with acid
  filter automation, 128 BPM), `Cinematic Drift` (ambient with volume
  automation, 76 BPM). They exist in memory and as files in `examples/demos/`.

## Run

```bash
go run .                                  # empty project
go run . examples/demos/neon-drive.wisp   # open a demo
go test ./...
go tool mygo vet                          # element-lifetime check
go tool mygo build                        # package into build/
```

Windows audio today uses `winmm` waveOut: 3 × 1024-frame buffers, 16-bit PCM.
Everything above the backend is sample-rate agnostic.

## Keys

| Key | Action |
| --- | --- |
| Space | play / pause |
| Tab | cycle Arrange → Mixer → Piano roll |
| ⌘/Ctrl + K | focus the command box |
| ⌘/Ctrl + S | save project |
| ⌘/Ctrl + Shift + S | save as |
| ⌘/Ctrl + R | render to `~/Music/Wisp` |

## Commands

The command box and the agent bridge run the same commands:

```
state
transport.play | transport.pause | transport.stop | transport.seek <beat>
bpm.set <bpm>                          loop.set <enabled> <start> <end>
track.add <name> [midi|audio|bus]      track.remove <id>
clip.add <track> <start> <length>      clip.delete <clip>
note.add <track> <clip> <key> <start> <length> <vel>
fx.add <target> <plugin>               fx.remove <target> <index>
demo.list | demo.load <id>
project.new | project.open <path> | project.save <path> | project.render <path>
project.import <path> <track>          plugin.list | plugin.scan
undo | redo
```

`<track>` accepts an id or a name; `<target>` is a track id/name or `master`.

`project.render` returns at once: it bounces a snapshot of the project on a
background goroutine, so a long song never freezes the UI or the agent that
asked for it.

An agent reads `%AppData%\Wisp\agent.json` for `url` and `token`, then:

```bash
curl -s -H "Authorization: Bearer $TOKEN" $URL/state
curl -s -H "Authorization: Bearer $TOKEN" $URL/exec \
  -d '{"cmd":"demo.load","args":{"id":"berlin-deep"}}'
```

## Layout

```
main.go              assembly: registry → session → bridge → window
internal/model       .wisp project format, notes, envelopes, repair
internal/dsp         filters, ADSR, reverb, dynamics, saturation
internal/sound       synth and drum kit behind one Instrument interface
internal/audio       WAV I/O, scheduler, graph, offline render, waveOut backend
internal/plugins     registry, built-in FX, DLL loader, exec protocol
internal/session     document state, undo, commands, export
internal/demo        the three demos
internal/agent       loopback HTTP bridge
internal/view        MyGo views; every frame is rebuilt from state
tools/preview        renders the UI to PNG without a window
tools/demofiles      writes examples/demos/*.wisp
```

Design rule: `internal/view` reads state and calls session methods; it never owns
audio. `internal/audio` never imports `ui`. That is what lets an agent drive the
whole session over HTTP while a human drags clips in the same window.
