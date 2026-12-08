# Tasks

## 1. Copy split

- [x] 1.1 Keep the Chinese markup as the default document and add
  `data-i18n` / `data-i18n-aria` keys to every translatable node.
- [x] 1.2 Put the English dictionary in `website/i18n.js` with `apply()` and
  `t()`; capture each node's original `innerHTML` on first paint so switching
  back to Chinese needs no second dictionary and a missing key falls back to
  Chinese instead of blanking the page.
- [x] 1.3 Move runtime strings in `app.js` (form labels, probe states, picker
  suffixes, copy confirmation) onto `t()`, and repaint on `wisp:lang`.
- [x] 1.4 Add a `.lang` toggle in the header; persist the choice in
  `localStorage` and default from `navigator.language`.

## 2. Layout safety

- [x] 2.1 Keep `id`-bearing nodes out of translated parents — `innerHTML`
  rebuilds children and cached references (`#dl-text`, `#hero-size`) go stale.
- [x] 2.2 Split the hero fine print so `#hero-size` survives a language switch.
- [x] 2.3 Add `.lang` styling that matches the GitHub pill without widening the
  390 px header.

## 3. Verification

- [x] 3.1 Teach `tools/site-audit.mjs` a `--lang en` mode: it polls for
  `WispI18N` (the first evaluate can land in the about:blank context),
  switches in-page, then fails on an empty node, leftover Chinese, or a wrong
  `<html lang>`.
- [x] 3.2 Run the audit at 390 / 768 / 1440 in both languages; overflow must
  stay at -15 px (scrollbar) and 100 i18n nodes must all render.
- [x] 3.3 Deploy with `tools/site.ps1 -Deploy` and capture
  `docs/evidence/site-en-full.png`, `site-mobile-en.png`, `site-tablet-en.png`.

<!-- Stable numeric IDs keep parallel claims working. `oar done <change-id>` checks all boxes and archives. -->
