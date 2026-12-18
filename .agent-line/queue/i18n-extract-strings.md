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
- Rendered output is byte-identical to `main` before the change, checked by
  replaying one recorded event sequence, not by waiting on a live run. The
  same wait does not give the same election (four runs of `main` with 5
  members at timeScale 3 all reached Term 1 after 15 s, with leaders 2, 3, 1
  and 4), so a timed capture can differ between identical builds.
  - Add a replay harness under `scripts/i18n-replay/` (not a hold path, and
    outside the `scripts/*.test.mjs` glob, so CI does not run it). It drives
    the real page with Playwright (`require('playwright')`,
    `chromium.launch()`; WebGL is software rendered and slow, so allow 90 s
    timeouts) served by
    `cd web && npm ci && npm run wasm && npx vite --mode wasm --host 127.0.0.1 --port 18950`.
    It replaces the simulation without changing any file under `web/`:
    `page.route` answers `**/wasm/quorum.wasm` with an empty valid module
    (`application/wasm`) and `**/wasm/wasm_exec.js` with a stub `Go` whose
    `run()` dispatches `quorumsim-ready`; `page.addInitScript` installs a
    fake `window.quorumSim` whose `start()` keeps the event callback, and
    whose `kill`, `restart`, `pause`, `resume` and other methods record their
    calls. The harness delivers events only when told to.
  - Record the event sequence once from the real `main` wasm (5 members,
    timeScale 3) and commit it as `scripts/i18n-replay/events.json`, split
    into checkpoints: a new round; an election start and votes; a leader
    elected; after a click on "讓隊長下線" the leader's `stopped` event and
    the next election; after a click on "暫停" the paused `clock` event; and a
    halted member if the recording reaches one. At each checkpoint the harness
    delivers that checkpoint's events, waits for two animation frames, and
    captures: `.title-card` `innerHTML`, the legend `innerHTML`, the feed card
    `textContent`, the `title` and `aria-label` of every element in the HUD,
    and every `.member-label` `textContent` and `title` (wait for the labels
    to exist after the cat model loads). It also asserts that the clicks
    called the fake `kill` with the recorded leader id and the fake `pause`.
    Whole logs are compared; nothing is masked, because the replay fixes
    every number.
  - Before using it, prove the harness on unchanged `main`: two captures of
    `main` must be identical, and changing one Chinese label in a scratch copy
    (for example "重新開局", not committed) must make the comparison fail.
    Report both results in the pull request body.
  - Then compare `main` with the branch and report "identical" or the exact
    diff. The next item (`i18n-english`) reuses the same harness and
    recording.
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
