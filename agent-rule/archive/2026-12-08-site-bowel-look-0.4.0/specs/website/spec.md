# website Specification Delta

## ADDED Requirements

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
