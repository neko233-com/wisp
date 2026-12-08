# Project rules

This file contains team-authored guidance. Add architecture, coding standards, review policy, and exact test commands here. It is never replaced by `oar sync`.

## Domain: Audio / sound (audio, media)

SFX, music, voice, mixing, and interactive audio.

- Record loudness targets, sample rate, format, and playback platform.
- Attach the audio file plus an import/mix log or analyzer output.
- Check clipping, looping, and channel layout; do not claim a listen test you did not perform.

### Design checklist

- Loudness and dynamic range
- Format and channel layout
- Loop points and licensing

## Verification

- Add tests for behavior changes and run the project's existing quality checks.
- Record actual commands and results when useful; do not invent execution results.
- Keep parallel changes inside their declared scope; use `oar graph` to find overlap.
- Prefer the fast path. Do not write proposal/design ceremony unless the change is complex, risky, or needs review of alternatives.
