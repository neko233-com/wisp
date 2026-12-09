# Tasks

- [x] 1.1 Rebuild `v0.4.1` on the release-tooling fixes: the tag pointed at 18ac604 while `main` already carried `89494b8` (release staging, mirror URLs) and `04486f3` (actions v7). Moved the tag to `04486f3`, force-pushed, and published through `release.yml` twice (`48363677432` dispatch, `48363673659` tag push), both success.
- [x] 1.2 Staged the rebuilt assets from the release and redeployed: CDN and release now share one sha256 per file (setup `5f20a1d5…`, zip `3106826a…`, CLI `91aded11…`).
- [x] 1.3 Wrote `docs/release-notes/v0.4.1.md` with sizes and digests and applied it (`gh release edit --notes-file`); the auto-generated body was a single changelog link.
- [x] 1.4 Moved the tag once more to `348716f` (docs only, assets untouched) so `v0.4.1` == `main`, and cancelled the duplicate build the tag push started (`48364315597`) before it could clobber the digests the notes publish.
- [x] 1.5 Verified: CI `48364285850` on `348716f` success; site 200 for page, `sources.json`, installer 4,798,193 B; release not draft, not prerelease.

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
