---
item: architecture-i18n
result: done
---
## Summary

Documented the front end's i18n structure in `docs/architecture.md`, checked
against the code on `main`:

- "Front end (`web/src`)": the diagram now has `i18n/` and `assets/`. Its edges
  equal `ALLOWED` in `scripts/web-import-direction.test.mjs`. The folder list
  describes `i18n/`, says that `sim/` imports no other folder and exposes
  `labelKey` for the HUD to resolve, and says that `scene/` imports `i18n/` and
  `assets/`.
- "Seams": added a row for `t()` and the two dictionaries, and a sentence on
  the order `detectLang` uses.
- "Rules and what enforces them": added a row for identical keys, the same kind
  of entry and the same placeholders per key, enforced by
  `scripts/web-i18n.test.mjs`.
- "Where to add things": added an entry for a UI string, with one pointer to
  the manual harness `scripts/i18n-replay/` and its README.

In `readme.md`, the sentence before the in-page controls table now says that
the page has Traditional Chinese and English with a `中` / `EN` toggle, and
which language it shows first.

## Tests run

The full check of `docs/night-runner.md` section 4.1 runs on the tip (results
in the pull request body). Only documentation changed.

## Questions
