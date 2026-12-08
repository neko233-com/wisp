# website Specification Delta

## ADDED Requirements

### Requirement: Bilingual page without a build step

The site SHALL serve Chinese and English from one document. Chinese is the
markup; English lives in `website/i18n.js`; a translated node carries
`data-i18n="key"`. No framework, no build step, no third-party script.

#### Scenario: Switch to English and back

- **WHEN** a visitor clicks the language toggle in the header
- **THEN** every `[data-i18n]` node renders English, `<html lang>` becomes `en`,
  and `<title>` / meta description follow
- **AND** clicking again restores the original Chinese without reloading
- **AND** the choice survives a reload via `localStorage`

#### Scenario: Missing translation degrades safely

- **WHEN** a key exists in the markup but not in the English dictionary
- **THEN** the node keeps its Chinese text
- **AND** no node is left empty

### Requirement: Runtime strings follow the language

Strings the page composes (download button label plus size, probe status and
note, source-picker suffixes, copy confirmation) SHALL come from the same
dictionary and repaint when the language changes.

#### Scenario: Button label after switching

- **WHEN** the page is in English and the visitor picks the portable form
- **THEN** the primary button reads `Download portable zip · 9.00 MB`
- **AND** the download link ends in `.zip`

### Requirement: Sizes print two decimals

Every size the site publishes SHALL use MB with two decimals, and a non-empty
file never reads `0.00 MB`. This applies to `sources.json`, the hero fine print
and the button labels.

#### Scenario: Portable zip size

- **WHEN** the 9,435,454 B portable zip is staged
- **THEN** `sources.json` reports `9.00 MB`, not `9 MB`

### Requirement: The audit gate covers language

`node tools/site-audit.mjs <url> --lang en` SHALL switch the page in a real
browser and fail on an empty translated node, Chinese left in the English
render, or a wrong `<html lang>`.

#### Scenario: Green run

- **WHEN** the audit runs against the deployed site in either language
- **THEN** it reports 100 translated nodes, zero empty, zero leftover Chinese in
  English, and overflow within one scrollbar width
