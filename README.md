# Wisp 0.4.4

Agent-native audio workstation. Go engine, MyGo native GPU UI, everything in one
binary plus a headless CLI for agents. Reaper is the bar — arrangement timeline,
MIDI, mixing, a plugin folder, offline render, project interop — but every one of
those actions is also a command, and every change an agent makes lands in the
same undo history a human uses.

The face is a Logic Pro session: charcoal panels, one blue accent, an LCD, round
transport pucks, quiet grid lines. The engine underneath is ours and the layout
is platform neutral — nothing here is macOS-only chrome.

![Wisp arrange view](preview.png)

![Wisp mixer](preview-mixer.png)

## Download

- Site: **https://wisp.neko233.com** (mirror picker measures every source and
  hands you the fastest one)
- Release assets: **https://github.com/neko233-com/wisp/releases/tag/v0.4.4**

## Platform

- Verified target: **Windows amd64**. Built and tested with Go 1.27, MyGo v0.11.
- **No 32-bit build.** `GOARCH=386` is unsupported; do not ship it.
- **`CGO_ENABLED=0`.** No cgo, no C ABI, no shared-library plugins. If `go list`
  ever reports a `CgoFile`, the build is wrong.
- Linux/macOS build from the same sources (audio backend is stubbed there), but
  they are not part of the current verification gate.

## What is here

- **Arrange** — bar/beat ruler, clips with MIDI previews and waveforms, drag
  clips, drag the playhead, loop region, striped track headers with M/S chips,
  per-track meters.
- **Mixer** — Logic-style strips: recessed fader with 0/-6/-12/-24 dB marks,
  twin meters, pan, mute/solo, FX chain label, master strip with live L/R.
- **Piano roll** — click to add notes, drag to move, quantize, delete.
- **Engine** — 48 kHz float graph, polyphonic synth and GM drum kit, biquad EQ,
  compressor, limiter, tape, chorus, delay, Freeverb, per-track and master FX,
  buses, automation, 24-bit WAV render.
- **Recording** — an armed audio track captures the selected device (winmm
  waveIn, still cgo-free) into `recordings/` next to the project, anchored to the
  playhead, one undo. An armed MIDI track records from a port, from the window's
  keys, or from `midi.feed`. A machine with no device fails with a named error
  instead of hanging; `wisp input list` says what is available, and marks the one
  selected. Count-in (`record.start --arg countin=1`) rolls one bar of click
  without shifting the take: frames and notes before the playhead are dropped.
- **Input monitoring** — off by default, on per take, off again when the take
  closes. Captured blocks go through a ring the audio thread drains (oldest block
  dropped, so latency never grows) and the inspector shows the input peak. The
  chosen endpoint, monitor, count-in and latency live in
  `%AppData%\Wisp\devices.json`, per machine.
- **Latency compensation** — a 20 ms interface puts the take 20 ms before the
  playhead, where it was played, without changing its length. `record.start
  --arg device=N` overrides the endpoint for one take and does not write back.
  The inspector also shows the queue the output device still holds
  (`waveOutGetPosition`), so the typed number has a measured floor.
- **Punch and loop record** — `record.start --arg from=8.5 --arg to=9.5` keeps
  only that window and starts the clip at `from`; the inspector's *Punch to loop*
  switch does the same with the loop range. With the loop on and no punch, every
  wrap lands its own clip and wav, and one undo removes the whole performance.
- **Time and pitch** — `clip.stretch 2` doubles a clip's duration at the same
  pitch, `clip.pitch +12` moves it an octave without changing its length. Pure Go
  WSOLA, computed offline and cached per clip, never on the audio thread.
- **Metronome** — beats and bar accent while playing, in the project so it saves
  and undoes, and never in a render.
- **Plugins** — a folder scan at start: `plugins/<id>/plugin.json` with an
  out-of-process child speaking JSON lines (any language). Drop a folder next to
  the binary and it loads; the seven built-in effects go through the same
  interface, so a folder plugin is not a second-class citizen. Wisp is pure Go
  with `CGO_ENABLED=0`, so shared libraries are rejected on purpose — see
  [docs/PLUGIN.md](docs/PLUGIN.md). Child processes are started hidden — no
  console windows flash while plugins load.
- **Formats** — `.wisp` native, plus REAPER `.rpp` and Standard MIDI `.mid`
  import/export and Ableton `.als` import. See [docs/FORMATS.md](docs/FORMATS.md).
- **Agent bridge** — a loopback HTTP server with a bearer token, written to
  `%AppData%\Wisp\agent.json`, exposing `/state`, `/exec`, `/openapi.json`. The
  same command surface is in the UI's command box (⌘K).
- **CLI** — `wisp` drives projects with no window at all: create, inspect, edit,
  convert, bounce, list plugins, install sample packs.
- **Sample library (external)** — four CC0 packs live in a separate public repo,
  [`neko233-com/wisp-open-library`](https://github.com/neko233-com/wisp-open-library),
  and install into `%AppData%\Wisp\library` only on request: `wisp library get
  neon-kit`, or press SYNC in the Library tab. Nothing is bundled, nothing is a
  submodule, and every download is SHA-256 verified. See
  [docs/LIBRARY.md](docs/LIBRARY.md).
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
pwsh tools/package.ps1                    # build + installer + portable zip
```

Playback and capture go through three Windows stacks, picked in this order:

| Stack | Latency | Why it is here |
|---|---|---|
| ASIO | the driver's own buffer, typically 3–10 ms | the interface's real driver; one client, so Wisp owns it |
| WASAPI | 20 ms client buffer, ~22 ms measured here | the OS shared engine, on every machine |
| waveOut | ~64 ms | the floor: hardware the other two refuse |

All three are called through `syscall` and the COM vtable slots — `CGO_ENABLED=0`
holds, there is no SDK, no C header and no cgo. ASIO is reached through the flat
C entry points its DLL exports (`ASIOInit`, `ASIOCreateBuffers`, …); the driver
list comes from `HKLM\SOFTWARE\ASIO`. The wave-format struct is built as bytes
because `WAVEFORMATEX` is 18 bytes with 1-byte packing and a Go struct would be
20 — every field after `wBitsPerSample` would shift and Initialize would answer
`AUDCLNT_E_UNSUPPORTED_FORMAT`.

A device that runs at 44.1 kHz while the project runs at 48 kHz is normal (a
virtual cable, an HDMI endpoint). WASAPI's shared engine refuses a rate other
than its own, so the stream opens at the device rate and a resampler bridges the
gap on the last hop, in both directions. The project keeps its rate.

`devices.json` holds `backend` (`auto`/`asio`/`wasapi`/`waveout`) and `output`
(the WASAPI endpoint index, `-1` for the console default). `WISP_AUDIO` and
`WISP_AUDIO_DEVICE` override them for one run. An explicit backend that fails
reports why instead of quietly choosing another; `auto` walks the table above.

## CLI

`wisp` is the same document code the window uses, minus the window. Exit codes:
0 ok, 1 failure, 2 usage error.

```bash
wisp version | help

wisp new song.wisp --bpm 128              # fresh project with a starter track
wisp demo list                            # built-in demos
wisp demo berlin-deep -o song.wisp        # write a demo to disk

wisp state song.wisp                      # project as JSON
wisp exec song.wisp bpm.set --arg bpm=140 --save
wisp exec song.wisp track.add --arg name=Pad --arg kind=midi
wisp exec song.wisp fx.add --arg target=master --arg plugin=wisp.eq --save

wisp render song.wisp -o bounce.wav       # prints: rendered <path>  <sec>  <MB>
wisp import loop.wav song.wisp --track Pad
wisp convert song.rpp song.wisp           # format interop
wisp convert song.wisp song.mid
wisp plugins --json

wisp input list                           # capture devices, MIDI ports, [selected]
wisp input list --json
wisp record take.wav --seconds 5          # straight capture, no project
wisp exec song.wisp record.start          # arm a track, then record into it
wisp exec song.wisp record.start --arg countin=1   # one bar of click first
wisp exec song.wisp record.start --arg device=1    # this take, another interface
wisp exec song.wisp record.start --arg from=8.5 --arg to=9.5   # punch
wisp exec song.wisp input.use --arg audio=1 --arg monitor=true --arg latency=20
wisp exec song.wisp midi.feed --arg note=C4 --arg vel=0.9
wisp exec song.wisp clip.stretch --arg track=trk-1 --arg clip=clp-1 --arg ratio=2

wisp library index                        # external CC0 packs
wisp library get neon-kit
```

`--arg k=v` coerces `true`/`false`/numbers; `--args '{"k":1}'` passes a JSON
object for complex commands.

## Keys

| Key | Action |
| --- | --- |
| Space | play / pause |
| Tab | cycle Arrange → Mixer → Piano roll |
| ⌘/Ctrl + K | focus the command box |
| ⌘/Ctrl + S | save project |
| ⌘/Ctrl + Shift + S | save as |
| ⌘/Ctrl + R | render to `~/Music/Wisp` |
| R | record / stop a take on the armed track |
| M | metronome on / off |
| S | split the selected clip at the playhead |
| ⌘/Ctrl + D | duplicate the selected clip |
| Delete | delete the selected clip |

## Commands

The command box, the agent bridge and `wisp exec` run the same commands:

```
state
transport.play | transport.pause | transport.stop | transport.seek <beat>
bpm.set <bpm>                          loop.set <enabled> <start> <end>
track.add <name> [midi|audio|bus]      track.remove <id>
clip.add <track> <start> <length>      clip.delete <clip>
clip.split <track> <clip> <beat>       clip.duplicate <track> <clip> <at>
clip.move <track> <clip> <to track> <start>
clip.bounce <track> <clip>             # freeze to audio, undo brings the notes back
note.add <track> <clip> <key> <start> <length> <vel>
note.set <track> <clip> <index> [--key --start --length --vel]   note.delete <track> <clip> <index>
fx.add <target> <plugin>               fx.remove <target> <index>
fx.param <target> <index> <name> <value>   fx.mix <target> <index> <value>
send.add <track> <bus> <level>         send.remove <track> <index>
automation.set <track> <param> <beat> <value>   automation.clear <track> <param>
timesig.set <num> <den>                master.gain <value>
track.duplicate <track>                track.move <track> <index>
clip.stretch <track> <clip> <ratio>    clip.pitch <track> <clip> <semitones>
record.start [countin,device,from,to] | record.stop   metronome <on> [level]
midi.feed <note|key> [--vel] [--off]   input.list | input.use [audio,midi,latency]
monitor <on>                           input.level
output.list | output.use [backend,device]
render <project> -o out.mp3            # mp3 needs ffmpeg; WISP_FFMPEG names it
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
cmd/wisp             headless CLI entry point
internal/model       .wisp project format, notes, envelopes, repair
internal/dsp         filters, ADSR, reverb, dynamics, saturation, WSOLA stretch
internal/sound       synth and drum kit behind one Instrument interface
internal/audio       WAV I/O, graph, offline render, ASIO/WASAPI/waveOut + resampler
internal/plugins     registry, built-in FX, exec protocol, hidden children
internal/formats     RPP / SMF / ALS import and export
internal/library     external sample library: index, verified download, local scan
internal/session     document state, undo, commands, export
internal/cli         the `wisp` command surface
internal/demo        the three demos
internal/agent       loopback HTTP bridge
internal/view        MyGo views; every frame is rebuilt from state
agent-rule/          OpenAgentRule specs, archive and project config
tools/preview        renders the UI to PNG without a window
tools/demofiles      writes examples/demos/*.wisp
```

Design rules: `internal/view` reads state and calls session methods; it never
owns audio. `internal/audio` never imports `ui`. `internal/session` is the only
writer of the project. That is what lets an agent drive the whole session over
HTTP while a human drags clips in the same window.

## Process

Changes go through [OpenAgentRule](https://github.com/neko233-com/OpenAgentRule):
`oar propose` → implement → `oar evidence add` → `oar validate` → `oar done`.
Active spec lives in `agent-rule/specs/`, history in `agent-rule/archive/`.
Evidence for the 0.4.2 changes is in `docs/evidence/` and `testdata/evidence/`.

## Known limits

- The input offset is still a number you type (`latency` in devices.json). The
  output queue is measured (`out` in the inspector, `outputLatencyMs` in state)
  and 22 ms is what a shared-mode WASAPI endpoint reports here, so that is the
  floor for the typed value — not a measurement of the whole round trip.
- ASIO is written and wired, but this machine has no driver: the registration
  read, the DLL load, the entry-point lookup and the "no driver installed" path
  are tested, the buffer callback has not been heard. Install a driver, set
  `backend` to `asio`, and the same code path runs.
- Exclusive-mode WASAPI is not offered. It locks the endpoint away from every
  other app and requires the device's exact mix format; shared mode plus the
  resampler covers the DAW case without that cliff.
- With speakers an open mic will feed back — the monitor is off by default for
  that reason.
- Pitch and stretch are offline: a 20-minute clip at 4× takes a moment to cache.
- `.als` is import-only by design.

