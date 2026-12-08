# website Specification

## Purpose

website behavior and requirements.

## Requirements

### Requirement: Site is published, not hand-uploaded

The site MUST be produced from `website/` by a command in `tools/`, and served on
`https://wisp.neko233.com`. `cf deploy website` is the publish step; `cf pages
deploy` is not available in this CLI and MUST NOT be reintroduced.

#### Scenario: Publishing after a build

- **WHEN** `pwsh tools/package.ps1` has produced the binaries and the operator runs
  `pwsh tools/site.ps1 -Deploy`
- **THEN** the three binaries are staged into `website/download/`, `sources.json`
  carries the current version and sizes, the Worker is updated, and
  `https://wisp.neko233.com/` returns 200 within one deploy cycle

#### Scenario: Binaries never enter git history

- **WHEN** `git status` runs after staging
- **THEN** `website/download/*.exe`, `website/download/*.zip` and `.cloudflare/`
  are ignored; only the page sources, `sources.json` and the asset images are
  tracked

### Requirement: The fastest reachable download source wins

The page MUST measure every mirror declared in `sources.json` and hand the user
the fastest reachable one, falling back to GitHub Releases when none is reachable.

#### Scenario: Probe cost is bounded

- **WHEN** the page loads and probes run
- **THEN** exactly one probe is issued per source, it requests at most 64 KB with
  a range header, breaks the read as soon as the budget is met (even when the
  server ignores the range and answers 200 with the whole file), and gives up
  after 6 s

#### Scenario: A dead mirror never wins

- **WHEN** a source answers 404, is unreachable, or times out
- **THEN** it is marked 不可达, is never chosen as the download link, and the
  status line says the page fell back to GitHub Releases

#### Scenario: Choice is remembered, and overridable

- **WHEN** the probe finishes, or the user picks a source from the selector
- **THEN** the measurement is cached in `sessionStorage` for 30 minutes, the
  selector shows which source is fastest, and the chosen link points at that
  source's URL for the selected file

#### Scenario: The list is usable before the probe returns

- **WHEN** the manifest has loaded but no probe has settled yet
- **THEN** the three download rows are already rendered with working links, and
  the status line says 正在测速… instead of an empty area

### Requirement: The published page is verified, not eyeballed

`node tools/site-audit.mjs <url>` MUST drive a headless browser, wait for the
probe to settle, and fail when the page did not reach the state a user sees.
A screenshot taken at load time is not evidence.

#### Scenario: Audit passes on the live site

- **WHEN** the audit runs against `https://wisp.neko233.com/`
- **THEN** it reports three rows with non-empty links, a settled status line
  naming the fastest source, the hero size matching `sources.json`, three demo
  players, and exits 0

#### Scenario: Audit catches a broken page

- **WHEN** the list is empty, a link is empty, or the status never settles
- **THEN** the audit prints the failing condition and exits 1

#### Scenario: Screenshot shows the settled page

- **WHEN** `--shot <path>` is given
- **THEN** the full page is captured after the probe settled, at 1440 px wide

### Requirement: Paper-light, typography-first page

The site MUST follow the bowel.dev language: a paper background, ink type, one
accent color, no card borders or shadows on content blocks, screenshots as the
main evidence, and centered kicker / title / one-sentence sections. A dark
product screenshot on paper is the intended contrast — the page is not a dark
theme of the app.

#### Scenario: Reading order

- **WHEN** the page loads at 1440 px
- **THEN** the hero is a pill, one oversized headline, one paragraph, a form
  selector, a primary download button, probe status and a small print line; the
  large Arrange screenshot follows immediately

#### Scenario: Sections earn their space

- **WHEN** a section is added
- **THEN** it uses a grey kicker, an 800-weight headline, at most one sentence of
  explanation, and puts images or a table before further prose

### Requirement: One form at a time, always a working link

The download area MUST show a single form selector (安装包 / 便携版 / Agent CLI)
and one primary button, instead of a list of every file.

#### Scenario: Switching the form

- **WHEN** the visitor picks 便携版
- **THEN** the primary link becomes the portable `.zip` from the chosen source,
  the label becomes that form's name and size, and both selectors (hero and
  closing section) show the same selection

#### Scenario: Before the probe settles

- **WHEN** `sources.json` has loaded but no mirror has answered yet
- **THEN** the primary button already points at the default source and the status
  line says 正在测速…

### Requirement: No horizontal overflow at any width

A page wider than the viewport is a bug, and a phone is where it shows up first.

#### Scenario: Audit at three widths

- **WHEN** `node tools/site-audit.mjs <url> --width 390 | 768 | 1440` runs
- **THEN** each run reports `scrollWidth - innerWidth <= 1`, the three form tabs,
  a non-empty download link, a settled probe, three demo players, and exits 0

#### Scenario: A long command does not widen the page

- **WHEN** a `<pre>` with a long line sits inside a grid column
- **THEN** the column shrinks (`min-width: 0`) and the block scrolls on its own
