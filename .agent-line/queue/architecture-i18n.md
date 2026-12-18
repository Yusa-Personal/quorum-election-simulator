---
id: architecture-i18n
status: ready
created: 2026-12-18T22:41:00+08:00
dependsOn: [i18n-english]
merge: runner
---
## Goal

After `i18n-extract-strings` and `i18n-english` have landed, bring
`docs/architecture.md` up to date with the front end's i18n structure, and fix
any sentence in `readme.md` that describes the UI as Chinese-only (it currently
says "labels are in Traditional Chinese" near the in-page controls list). Docs
only. Later owner items that need the documented i18n structure use
`dependsOn: [architecture-i18n]`.

The run reads the merged code, not the two items: the items describe intent,
the code on `main` is the source of every statement. What those items add:
`web/src/i18n/` (`zh-Hant.ts`, `en.ts`, `index.ts` with `t`, `setLang`,
`onLangChange`, `detectLang`), an `i18n` entry in
`scripts/web-import-direction.test.mjs`, `scripts/web-i18n.test.mjs`, the
replay harness `scripts/i18n-replay/`, a HUD language toggle, and language
detection. Sections of `docs/architecture.md` to change: "Front end
(`web/src`)" (diagram and folder list), "Seams" table, "Rules and what enforces
them" table, "Where to add things" list.

## Acceptance criteria

1. The front-end diagram and folder list in "Front end (`web/src`)" include
   `i18n/`. Its edges equal the merged `ALLOWED` in
   `scripts/web-import-direction.test.mjs` exactly, read from that file on
   `main` (every folder that may import `i18n`, and what `i18n` may import).
   The folder list says what `i18n/` holds and that `sim/` does not import it
   (it exposes `labelKey`, which the HUD resolves), if the merged code
   confirms that.
2. The "Seams" table gains a row naming the two dictionaries and `t()`
   (file paths as merged) and what they separate, plus one sentence on
   language selection (order of `?lang=`, saved choice, browser languages)
   taken from the merged `detectLang`.
3. The rules table gains a row: both dictionaries have identical keys (and the
   same string-or-function kind per key), enforced by
   `scripts/web-i18n.test.mjs`; and the existing import-direction row still
   matches the updated diagram. The `CI` sentence below the table stays true.
4. "Where to add things" gains an entry for adding or changing a UI string:
   edit both dictionaries; player-visible text never goes inline in TS outside
   `web/src/i18n/`; the key test and `npm run build` fail if one is missing.
   Mention `scripts/i18n-replay/` once, as a manual harness CI does not run,
   and add at most one pointer line to its own README if it has one.
5. Every statement added or changed is checked against the merged code
   (file exists, name exists, behaviour matches); the pull request body lists
   each changed section of `docs/architecture.md` and `readme.md`.
6. `readme.md`: the sentence about labels being Traditional Chinese is updated
   to say the page has Traditional Chinese and English with a language toggle,
   and which language is shown first (as merged). No other README text changes
   unless it also states the UI language.
7. Only documentation files change: no code, no tests, no scripts. The full
   check of `docs/night-runner.md` section 4.1 passes, and no hold path in
   `.agent-line/manifest.json` is touched.

## Out of scope

- Code changes of any kind, including fixing a mismatch found between the
  two i18n items and the merged code (report it in the pull request body).
- `docs/decisions.md`, `docs/night-runner.md`, and any `docs/**/*-spec.md`,
  `*-plan.md` or `*-requirements.md` (hold paths).
- Translating docs, documenting English wording, and the replay harness's own
  README beyond the one pointer line.
