# Tasks

- [x] 1.1 Route sends into the render graph (gsend, pre/post tap, build validation).
- [x] 1.2 Add the session edit layer: split, duplicate, move, resize, patch, notes.
- [x] 1.3 Add fx param/mix/bypass, instrument switch, sends, automation, time signature, master gain.
- [x] 1.4 Add track duplicate/move/flag/mix and clip delete.
- [x] 2.1 Expose every edit as an `exec` command and in the CLI usage text.
- [x] 2.2 Wire the UI: cross-track clip drag, S split, Cmd+D duplicate, Delete, mixer pan drag, send row.
- [x] 2.3 mp3 export (`wisp render -o out.mp3`, GUI MP3 button) through ffmpeg, silent child.
- [x] 2.4 Bounce: freeze a MIDI clip to audio on the same track, undo restores the notes.
- [x] 3.1 Tests: audio send/pre-post, session edit layer, bounce, mp3.
- [x] 3.2 Run `tools/checks.ps1` clean (build, cgo=0, vet, test, mygo vet).
