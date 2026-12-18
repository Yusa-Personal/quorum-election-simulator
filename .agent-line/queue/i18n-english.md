---
id: i18n-english
status: ready
created: 2026-12-18T22:11:00+08:00
dependsOn: [i18n-extract-strings]
merge: owner
---
## Goal

Add an English version of the page next to the Traditional Chinese one, with a
language toggle in the HUD. `i18n-extract-strings` has already moved all
visible text into `web/src/i18n/zh-Hant.ts` behind `t()`. This item adds
`web/src/i18n/en.ts` with the same keys, language selection, a 中 / EN button,
and live switching. No new npm dependency.

Files and selectors:

- `web/src/i18n/en.ts`: English dictionary, typed against the `zh-Hant`
  dictionary so a missing key fails `npm run build`. Role names are Leader,
  Candidate, Follower and Down; "成員 N" becomes "Member N". Keep the protocol
  terms already shown in English (Term, RequestVote, Heartbeat).
- `web/src/i18n/index.ts`: current language, `setLang()`, `onLangChange()`,
  `t()` reading the current language, and `detectLang()` (below).
- `web/src/ui/hud.ts`: a button `data-action="lang"` in the title card,
  showing `EN` while the page is Chinese and `中` while it is English
  (aria-label and title also come from the dictionary). On a language change
  the HUD re-renders its static text and the dynamic cells (status line, leader
  cell, majority, roster titles, pause text) from the current state without
  recreating the simulation, scene or event feed.
- `web/src/scene/mochi.ts`: member labels re-read their text on a language
  change.
- `web/src/main.ts`: wires the toggle; `hud.log` lines are rendered to text
  when written, so lines already in the feed keep their language.
- Source labels (`labelKey`) resolve through `t()` on every refresh.

## Acceptance criteria

1. Both `zh-Hant` and `en` dictionaries cover all visible text from
   `i18n-extract-strings` (HUD, log, member labels, source labels, tooltips,
   aria-labels).
2. `zh-Hant` output is unchanged: with the page in Chinese, the HUD
   `innerHTML` and the roster, label and log text match `main` before the
   `i18n-extract-strings` change, compared with the replay harness and the
   recorded `scripts/i18n-replay/events.json` from that item, at every
   checkpoint (no masking, no timed capture). The new `data-action="lang"` button is the
   only allowed difference: remove that element (and any wrapper this item
   adds only for it) from both captures before comparing, and say so in the
   pull request body.
3. Initial language, in this order: the `?lang=en` or `?lang=zh-Hant` query
   parameter; then the saved manual choice (`localStorage`, every read and
   write wrapped in `try/catch`, so the page works when storage throws); then
   `navigator.languages`, falling back to `navigator.language`: a first entry
   starting with `zh` gives `zh-Hant`, anything else gives `en`. This
   deliberately includes Simplified Chinese tags (`zh-CN`, `zh-SG`,
   `zh-Hans`), which also get `zh-Hant` (owner decision). Any other
   `?lang=` value, and any other saved value, is ignored. The detection
   function is pure (inputs: search string, saved value, languages list) and
   covered by node tests for each rule and for their order. The language is
   decided before the HUD is first rendered, so the page never shows one
   language and then switches to the other on load.
4. A 中 / EN toggle button in the HUD switches all text immediately, without
   restarting the simulation (same run, same Term, members and elapsed time
   keep going), and saves the choice to `localStorage`. Lines already in the
   event log keep the language they were written in; new lines use the new
   language. A `?lang=` parameter wins on load but does not overwrite the saved
   choice by itself; clicking the toggle saves. When the URL carries `lang`,
   the toggle also rewrites that parameter to the new language with
   `history.replaceState` (no reload, other parameters such as `?fps` kept),
   so reloading keeps the language just chosen.
5. `document.documentElement.lang` is set at runtime to the current language
   (`zh-Hant` or `en`) on load and on every switch. Verify with Playwright.
6. English role names are Leader / Candidate / Follower / Down; "成員 N" reads
   "Member N" in the leader cell, roster titles, member labels and log lines.
7. A `node --test` test in `scripts/` (extend `scripts/web-i18n.test.mjs`)
   imports both dictionaries and asserts that they have identical keys (and
   identical function-vs-string kind per key) and no empty strings.
8. At 375x667 with `?lang=en`, measured with Playwright (`require('playwright')`,
   `chromium.launch()`, 90 s timeouts, served with
   `cd web && npm ci && npm run wasm && npx vite --mode wasm --host 127.0.0.1 --port 18950`):
   `.title-card` `scrollWidth <= clientWidth`, every `button` and `.segmented`
   inside `.title-card` has its bounding box inside the card's bounding box,
   and `document.documentElement.scrollWidth <= innerWidth`. Repeat at
   320x640 and report the numbers for both widths and both states of the
   legend and feed in the pull request body. If 320 fails, fix it with CSS
   inside the existing `max-width: 640px` block of `web/src/style.css` (for
   example allowing the wrap) and say so. The 1280 px layout in Chinese stays
   as it is.
9. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- `web/index.html` (hold path): `<html lang="zh-Hant">` stays as the static
  default and `<meta name="description">` stays Chinese. `<title>` stays.
- `web/concepts.html`, `web/src/concepts.ts`, the scene titles in
  `web/src/scenery/*`, and `web/src/assets/cat-spike`.
- A third language, locale number or date formatting, README translation, Go
  code.
- Any file listed in `hold_paths` of `.agent-line/manifest.json`
  (`web/tsconfig*.json`, `web/vite.config.*`, `web/scripts/**`); dictionaries
  stay TypeScript modules.
- Judging English wording and how the toggle looks. A run cannot do that: list
  under `## Unresolved` that the owner should judge the English wording and the
  look of the toggle from screenshots at 375 and 1280 px wide, in both
  languages, and confirm they read well.
