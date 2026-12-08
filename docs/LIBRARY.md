# The sample library

Wisp ships without samples. The library is a **separate public repository**,
[`neko233-com/wisp-open-library`](https://github.com/neko233-com/wisp-open-library),
and installs into `%AppData%\Wisp\library` only when you ask for it. No submodule,
no vendored audio in the installer, no network at startup.

## Why out of tree

- The installer stays 4.40 MB instead of tens of MB, and a user who does not want
  samples downloads nothing.
- The library can version independently (new packs weekly) without a Wisp release.
- Packs are data, not code: a broken pack cannot break the app.

## Where things land

```
%AppData%\Wisp\library\<pack-id>\
  kick.wav
  snare.wav
  pack.json        # copy of the index entry that was installed
```

Override the folder with `WISP_LIBRARY_DIR`, and the repo with
`WISP_LIBRARY_REPO` (for a fork or an internal mirror).

## Index format

`index.json` at the repo root:

```json
{
  "name": "Wisp Open Library",
  "version": "1.0.0",
  "updated": "2026-12-08",
  "license": "CC0-1.0",
  "repo": "neko233-com/wisp-open-library",
  "packs": [
    {
      "id": "neon-kit",
      "name": "Neon Kit",
      "kind": "drums",
      "bpm": 124,
      "tags": ["kick", "snare", "hat", "clap", "synthwave"],
      "files": 6,
      "bytes": 396474,
      "url": "https://raw.githubusercontent.com/.../packs/neon-kit.zip",
      "sha256": "…",
      "license": "CC0-1.0"
    }
  ]
}
```

Each pack is a zip with the samples at its root. Downloads are capped at 256 MB
and verified against `sha256` before extraction; a mismatch aborts and leaves no
folder behind. Zip entries that escape the pack folder are rejected.

## CLI

```bash
wisp library              # installed packs + their folder
wisp library index        # remote catalogue (add --json for machines)
wisp library search bass
wisp library get neon-kit # or: get --all
wisp library rm neon-kit
wisp library path
```

Exit codes follow the rest of the CLI: 0 ok, 1 failure, 2 usage.

## App

`Library` in the sidebar (or Tab until it appears):

- `SYNC` installs every pack in the index that is missing, off the UI thread.
- `FOLDER` opens the install folder in Explorer.
- `REFRESH` rescans the disk (the folder is also rescanned at most once per 1.2 s).
- Click a sample to add it as an audio clip on a new track — same code path as
  `project.import`, so undo and the agent bridge see it.

## Agent

The bridge exposes the installed library as a command:

```bash
wisp exec song.wisp library.list
# [{"id":"neon-kit","name":"Neon Kit","files":6,"bytes":395784,"path":"…"}]

wisp exec song.wisp library.import --arg path='C:\…\neon-kit\kick.wav' --save
```
