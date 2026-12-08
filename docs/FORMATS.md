# Project formats

Wisp reads and writes more than its own `.wisp` format. The goal is that a
project made in another DAW can be opened, edited and bounced here, and that a
Wisp project can leave for a tool that has a feature we do not.

Everything goes through `internal/formats`:

```go
formats.Supported()        // []string{".wisp", ".rpp", ".mid", ".midi", ".als"}
formats.Detect(path)       // kind or error
formats.Import(path)       // *model.Project
formats.Export(p, path)    // error
formats.Summarize(p)       // human summary for logs and the CLI
```

`session.Open` calls `Import`, so double-clicking a `.rpp` in the app works the
same way as `wisp convert`.

## Matrix

| Format | Import | Export | Notes |
| --- | --- | --- | --- |
| `.wisp` | yes | yes | Native JSON project, full fidelity |
| `.rpp` (REAPER) | yes | yes | Tempo, track name/vol/pan/mute/solo, items, MIDI notes, WAVE refs |
| `.mid` / `.midi` | yes | yes | Type 1, tempo + track-name meta, running status |
| `.als` (Ableton Live) | yes | **no** | Import-only, see below |

## REAPER `.rpp`

The parser is a line scanner over `<KEY` / `>` blocks with a tokenizer that
handles quoted strings and backslash escapes. Tracks take `NAME`, `VOLPAN`,
`MUTESOLO`; each `ITEM` takes `POSITION`, `LENGTH`, `NAME` and either a
`SOURCE MIDI` (`HASDATA 1 <ppq> QN`, then `E <tick> <status> <d1> <d2>`) or a
`SOURCE WAVE` with a `FILE` path resolved relative to the project directory.

Export writes `<REAPER_PROJECT 0.1 "7.0" 0`, `TEMPO`, then one `TRACK` per
track and one `ITEM` per clip at 960 PPQ.

Wisp does not model Reaper's device chains, so per-track FX in an `.rpp` are
dropped on import and are not written on export. Audio items keep their file
reference but no stretch markers.

## MIDI `.mid`

Standard MIDI File type 1: track 0 carries tempo and end-of-track, every
following track carries a name meta event and its note events. Division is
fixed at 480 PPQ. Note-on velocity 0 is treated as note-off, running status is
honoured, and unmatched notes are closed at the track end.

## Ableton `.als` — import only

A Live set is gzipped XML (the reader also accepts plain XML). Wisp reads the
first `Tempo` value, then every `MidiTrack` and `AudioTrack`: names from
`EffectiveName`, volume/pan from the `Manual` value, `MidiClip` bounds from
`Time`/`CurrentEnd`, notes from `KeyTrack → MidiKey → Notes`, and audio paths
from `FileRef → Path`. Device sections in real sets often contain invalid UTF-8,
so the decoder runs non-strict with a pass-through charset reader.

Export is refused with an explicit error. A set we wrote would claim devices and
routing Wisp does not have; a Live user opening it would get a broken session
that looks valid. If that changes, it becomes a real exporter, not a flag.

## CLI

```bash
wisp convert song.rpp song.wisp      # import and save as native
wisp convert song.wisp song.mid      # hand a melody to another tool
wisp convert song.wisp bounce.wav    # bounce from the command line
wisp import loop.wav song.wisp       # add an audio file as a track
```
