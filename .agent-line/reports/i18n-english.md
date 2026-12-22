---
item: i18n-english
result: done
---
## Summary

The page now has an English version beside the Traditional Chinese one.

- `web/src/i18n/en.ts`: the English dictionary, declared with
  `satisfies { readonly [K in keyof typeof zhHant]: string }`. A missing key or
  an extra key fails `tsc --noEmit`, and so `npm run build`. Both cases were
  tried and reverted. Role names are Leader / Candidate / Follower / Down,
  "成員 N" is "Member N", and Term, RequestVote and Heartbeat keep their names.
  Two keys were added to both dictionaries for the toggle: `hud.lang` (`EN` in
  zh-Hant, `中` in en) and `hud.lang.label` (its aria-label and title).
- `web/src/i18n/index.ts`: `getLang()`, `setLang()`, `onLangChange()`, `t()`
  reading the current language, the pure `detectLang(search, saved, languages)`,
  and `withLang(search, lang)`. `withLang` rewrites only the `lang` parameter
  and leaves the other parameters as written, so `?fps` stays `?fps`.
- `web/src/main.ts`: decides the language before the HUD is built. The order is
  a valid `?lang=`, then the saved `quorum.lang`, then `navigator.languages`
  (or `navigator.language`). It sets `document.documentElement.lang` on load
  and on every change, and wires the toggle. The toggle switches the language,
  saves it, and rewrites an existing `lang` parameter with
  `history.replaceState`. Every `localStorage` read and write is in
  `try/catch`.
- `web/src/ui/hud.ts`: a `chip-btn lang-toggle` button with
  `data-action="lang"` in the title card. On a language change the HUD resets
  each static text and attribute in place. It then shows the dynamic cells
  again from the last clock event, the connection state and the last cluster
  state: status line with the source label, pause text, connection title,
  leader cell, majority and roster titles. The simulation, scene, feed and
  toggle states are not rebuilt. `hud.log` still takes final text, so feed
  lines keep the language they were written in.
- `web/src/scene/mochi.ts`: the label key includes the language, so member
  labels read their text again after a switch.
- `web/src/style.css`: the toggle sits in the title card's top right corner,
  out of the flow, and the masthead reserves 44 px for it. In English on wide
  screens (`min-width: 641px`, `html[lang="en"]`) the card is 448 px wide
  instead of 388 px, because the English control rows overflowed the 388 px
  card at 1280 px. The Chinese layout is untouched. Phones needed no change
  inside the `max-width: 640px` block other than the toggle's position: 320 px
  passes.
- `scripts/web-i18n.test.mjs`: tests that both dictionaries have identical
  keys, the same kind per key, no empty text and the same placeholders. It
  tests `t()` after `setLang`, the English role names, each `detectLang` rule
  and their order (Simplified Chinese tags included, invalid query and saved
  values ignored), and `withLang`.

## Tests run

- `node --test scripts/*.test.mjs` and `tsc --noEmit`: pass. The full check of
  `docs/night-runner.md` section 4.1 ran on the tip and is in the pull request
  body.
- Replay harness (`scripts/i18n-replay/`, recorded `events.json`, all five
  checkpoints, no masking). Before: `main` before `i18n-extract-strings`
  (`d3b9096^`), captured twice, identical. After: this branch with
  `?lang=zh-Hant`. The `data-action="lang"` button was removed from both
  captures, from the `.title-card` innerHTML and its entry in the
  title/aria-label list. The result is identical. No wrapper was added for the
  button.
- The same replay, clicking the toggle twice at every checkpoint (en and back):
  identical to the before capture. With one click per checkpoint, the English
  captures show no Chinese except the `中` button, its label and feed lines
  written before the switch.
- Playwright, live wasm page, 90 s timeouts. Checked: the initial language and
  `document.documentElement.lang` for zh-TW, zh-CN and en-US browsers; the first
  HUD render already in the decided language; the saved choice over the
  browser; `?lang=` over the saved choice without overwriting it; `?lang=fr`
  ignored; and the toggle switching immediately. It also checked: the leader
  cell, roster titles, member labels, status line and pause text in English;
  old log lines kept; the same run going on (a later Term, a new English line,
  no new round); the choice saved; and `?fps&lang=zh-Hant&members=5` rewritten
  to `?fps&lang=en&members=5` and back with `?fps` kept. With a
  `localStorage` that throws, the page works with no page error. The widths of
  criterion 8 at 375x667 and 320x640 pass in all four legend and feed states.
- The 1280 px zh-Hant layout of the title card and legend elements was
  compared with the base. Only the h1 and subtitle box widths changed (346 to
  302 px). No position, height or line count changed, and the subtitle stays on
  one line (258 px of text). The feed's height follows the live log and was not
  compared.

## Questions
