# release Specification Delta

## ADDED Requirements

### Requirement: A release tag names the tree it was built from

`v<version>` MUST point at a commit that carries the tooling that produced the
published assets — not an earlier commit fixed afterwards. When the tag is moved
for docs-only work the assets MUST NOT be rebuilt, because the digests in the
release notes describe the published bytes and a rebuild would invalidate them.

#### Scenario: Tooling fixed after the first publish

- **WHEN** the release script gains a fix after `v0.4.1` was first published
- **THEN** the tag is moved onto that fix and the release is rebuilt once
- **AND** `docs/release-notes/v0.4.1.md` digests match the uploaded assets
- **AND** a later tag move that only adds docs does not rebuild, and the duplicate
  workflow run it triggers is cancelled before it uploads

### Requirement: Release notes are written, not generated

Every release MUST carry a `docs/release-notes/v<version>.md` applied with
`gh release edit --notes-file`. `--generate-notes` alone is only a changelog
link and does not tell a visitor what changed or how to verify a download.

#### Scenario: Open the release page

- **WHEN** a visitor opens `releases/tag/v0.4.1`
- **THEN** the body names what changed and lists each asset with its size and sha256
