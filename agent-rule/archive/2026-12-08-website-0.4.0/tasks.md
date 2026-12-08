# Tasks

- [x] 1.1 Static site under `website/`: hero, three real screenshots, download list,
  capability grid, agent double column, sample library, format table.
- [x] 1.2 `website/app.js`: one probe per source, range read with abort, session
  cache, manual source picker, dead-mirror fallback to GitHub.
- [x] 1.3 `tools/site.ps1`: stage the three release binaries from `build/` and keep
  `sources.json` version and sizes in step. Binaries stay out of git.
- [x] 1.4 Publish as a Worker with static assets (`cf deploy`, not `cf pages
  deploy`) and serve it on `wisp.neko233.com`.
- [x] 2.1 Verify the domain end to end: 200 on `/`, current `/app.js`, readable
  `/sources.json`, downloadable `/download/*`.
- [x] 2.2 `pwsh tools/checks.ps1` still passes after the change.

<!-- Edit freely. Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
