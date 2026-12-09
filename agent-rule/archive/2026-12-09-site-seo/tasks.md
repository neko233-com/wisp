# Tasks

## 1. What a crawler saw

- [x] 1.1 Audit the head as it shipped: no `rel=canonical`, no `og:url`, no `og:type`, a **relative** `og:image` (breaks every share card), no Twitter card, no `robots.txt`, no `sitemap.xml`, no structured data.

## 2. Head and files

- [x] 2.1 Absolute OG/Twitter values (`og:image` + width/height, `og:url`, `og:site_name`, `og:locale` + alternate, `summary_large_image`) and a `rel=canonical`.
- [x] 2.2 `SoftwareApplication` JSON-LD: version, download URL, file size, licence, free offer, author. Parsed back with `ConvertFrom-Json` — no syntax slip.
- [x] 2.3 Add `robots.txt` (points at the sitemap) and `sitemap.xml` (two entries: `/` and the manifest).

## 3. Keep them true

- [x] 3.1 `tools/site-audit.mjs` now reads `link[rel=canonical]` and fails when it is missing.
- [x] 3.2 `tools/site.ps1` rewrites the version hardcoded in `index.html` when `mygo.json` bumps, so the brand, the release link and the JSON-LD cannot drift apart.
- [x] 3.3 Deploy, then verify with curl (PowerShell's client gets a bot-shaped 404 here): robots 200 with our `Sitemap:` line, sitemap 200 with 2 `<url>`, manifest 200, audit OK.

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
