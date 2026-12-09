# website Specification Delta

## ADDED Requirements

### Requirement: A share renders a card

The document SHALL carry absolute Open Graph and Twitter values: `og:title`,
`og:description`, `og:image` (with width and height), `og:url`, `og:type`,
`og:site_name`, `og:locale` plus an alternate, and a `summary_large_image`
Twitter card. A relative image URL is a bug: every unfurler resolves it
against its own origin.

#### Scenario: Paste the link into a chat

- **WHEN** an unfurler fetches `https://wisp.neko233.com/`
- **THEN** `og:image` is an absolute URL that returns 200
- **AND** the declared image size matches the served asset (1480×940)

### Requirement: Crawlers get a canonical and a map

The page SHALL declare `rel=canonical` at its own URL, and the site SHALL serve
`robots.txt` (with a `Sitemap:` line) and `sitemap.xml`.

#### Scenario: Crawl entry points answer

- **WHEN** a crawler requests `/robots.txt`, `/sitemap.xml` and `/sources.json`
- **THEN** each returns 200 with the right content type
- **AND** `robots.txt` names `https://wisp.neko233.com/sitemap.xml`
- **AND** the sitemap lists the page

### Requirement: Structured data describes the app

The page SHALL embed `SoftwareApplication` JSON-LD with name, category,
operating system, version, download URL, file size, licence and a free offer.
The block MUST parse as JSON.

#### Scenario: Version bump cannot desync it

- **WHEN** `mygo.json` version changes and `tools/site.ps1` stages the site
- **THEN** the version inside `index.html` (brand, release links, JSON-LD)
  is rewritten to match
- **AND** `sources.json` reports the same version

### Requirement: The audit fails on missing metadata

`tools/site-audit.mjs` SHALL fail when `link[rel=canonical]` is absent, so a
metadata regression cannot ship silently.

#### Scenario: Canonical removed by accident

- **WHEN** the deployed page has no canonical link
- **THEN** the audit exits non-zero naming the missing link
