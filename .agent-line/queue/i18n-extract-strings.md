---
id: i18n-extract-strings
status: ready
created: 2026-12-18T22:10:00+08:00
dependsOn: []
merge: owner
---
## Goal

Prepare the page for a second language without changing what players see today.
User-visible Traditional Chinese is hard-coded in four files. Move all of it
into one `zh-Hant` dictionary and read it through a lookup. English, a language
switch and language detection are the next item (`i18n-english`).

Strings to move:

- `web/src/ui/hud.ts`: every visible string in the HUD template (subtitle,
  `dt` labels, `.ctl-label` text, button text, legend items, tip), every
  `aria-label` and `title` (including the long `split-vote` tooltip and the
  `.conn` titles), `ROLE_TEXT`, the pause/resume text, the status line built
  from `sourceLabel`, "已暫停", "慢動作" and "選舉中", the leader cell ("成員 N",
  "選舉中…"), the majority cell ("N 票") and the roster `title`.
- `web/src/main.ts`: the nine `hud.log(...)` messages, including the
  connection-failure line.
- `web/src/scene/mochi.ts`: `ROLE_LABEL`, "停止", and the label title
  "成員 N · Term T".
- `web/src/sim/source.ts`: the two `label` strings. `sim/` may not import
  other folders (`scripts/web-import-direction.test.mjs`), so replace each
  `label` with a `labelKey` (`"source.local"`, `"source.wasm"`) and let the HUD
  resolve it.

Design:

- New folder `web/src/i18n/` with `zh-Hant.ts` (a typed dictionary object, no
  JSON: `web/tsconfig.json` is a hold path and has no `resolveJsonModule`) and
  `index.ts` exporting `t(key, params?)`. Strings with values are template
  functions or `{name}` placeholders, whichever is smaller. No new npm
  dependency. Keys must stay flat and stable; the next item adds an `en` file
  with identical keys.
- Add `i18n` to `ALLOWED` in `scripts/web-import-direction.test.mjs`: `i18n: []`,
  and let `ui`, `scene` and `.` import it. `sim` stays at `[]`.
- Keep `data-action`, `data-k` and `data-n` hooks and all class names as they
  are. Do not touch `web/index.html`; `<html lang>` and the meta description
  stay as they are.

## Acceptance criteria

- No Han character (`\p{Script=Han}`) remains in string literals or templates
  in `hud.ts`, `main.ts`, `mochi.ts` or `source.ts`, except inside code
  comments. Verify with a grep and list any exception in the pull request.
- Rendered output is byte-identical to `main` before the change. With
  Playwright (`require('playwright')`, `chromium.launch()`; WebGL is software
  rendered and slow, so allow 90 s timeouts) against
  `cd web && npm ci && npm run wasm && npx vite --mode wasm --host 127.0.0.1 --port 18950`,
  capture on `main` and on the branch, after the same fixed wait, and compare:
  `.title-card` `innerHTML`, the legend `innerHTML`, the feed card
  `textContent`, the `title` and `aria-label` attributes of every element
  inside the HUD, the roster `li` titles, and the first lines of the event log
  (`新的一局：N 位成員`, an election start, a vote). Also click "讓隊長下線" and
  "暫停" and capture the changed leader cell, pause text and log line. Event
  logs depend on timing, so compare line templates with numbers masked, not
  whole logs. Report "identical" or the exact diff in the pull request.
- The member label of the scene (`mochi.ts` label `textContent` and `title`)
  is identical for a leader, a follower and a stopped member, read from the
  page the same way.
- A new `scripts/web-i18n.test.mjs` imports `web/src/i18n/zh-Hant.ts` directly
  (Node type stripping, as `scripts/web-hud.test.mjs` does) and asserts that
  every entry is a non-empty string, or a function returning a non-empty
  string for sample arguments, and that `t()` returns the dictionary entry.
- `scripts/web-import-direction.test.mjs` passes with the new folder.
- The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- English text, a language toggle, language detection, `localStorage`, the
  `?lang=` parameter, and setting `document.documentElement.lang`.
- `web/index.html` (hold path), `web/concepts.html`, `web/src/concepts.ts`, the
  scene titles in `web/src/scenery/*`, and `web/src/assets/cat-spike`.
- Changing any Chinese wording, class name, selector or layout. Wording
  changes are not allowed even where it looks wrong; report them instead.
- Locale number or date formatting, `formatFactor`, README translation, Go
  code.
