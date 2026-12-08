# Change: format-interop

## Why

Describe the problem, the people affected, and the evidence that makes this worth doing.

## What changes

- Add the observable behavior.
- Call out breaking changes, migrations, and non-goals.

## Capabilities

- formats

## Workstream and boundaries

- Stream: formats
- Depends on: —
- Scope: internal/formats/**

State which files, assets, scenes, or documents this change owns. If two active changes overlap, split the work instead of editing the same files.

## Impact

- Affected code/assets:
- APIs/data/save compatibility:
- Risks and rollback:

## Required evidence

The `audio` domain requires primary evidence (one of: audio) and verification evidence (one of: log).

```bash
oar evidence add format-interop --type audio --path <primary-file> --description "what is visible"
oar evidence add format-interop --type log --path <verification-file> --description "command and result"
```
