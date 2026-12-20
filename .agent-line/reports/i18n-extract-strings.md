---
item: i18n-extract-strings
result: done
---
## Summary

All user-visible Traditional Chinese in `web/src/ui/hud.ts`, `web/src/main.ts`,
`web/src/scene/mochi.ts` and `web/src/sim/source.ts` now lives in one flat
dictionary, `web/src/i18n/zh-Hant.ts`, read through `t(key, params?)` from
`web/src/i18n/index.ts` with `{name}` placeholders. The sources expose a
`labelKey` (`source.local`, `source.wasm`) that the HUD resolves. `i18n` was added
to the import-direction rules (`i18n: []`; `ui`, `scene` and `.` may import it).
The modules import `../i18n/index` because the import-direction test resolves a
specifier as a file. `web/tsconfig.json`, `web/index.html`, class names, data
hooks and wording are unchanged, and no dependency was added.

Node cannot resolve extensionless imports between TypeScript files, so
`scripts/ts-resolve.mjs` adds a resolve hook (`module.registerHooks`, Node 22.15
or later) that retries a relative specifier with `.ts`. `scripts/web-hud.test.mjs`
now loads `hud.ts` dynamically after that hook, because `hud.ts` imports i18n.

The replay harness is under `scripts/i18n-replay/` with one recording of `main`
(`events.json`; five checkpoints; no member halted in the recording).

## Tests run

- Han scan (Node, `/\p{Script=Han}/u`) of the four files: no match anywhere,
  comments included, so no exceptions.
- Harness on unchanged `main`: two captures identical. A scratch change of
  "重新開局" to "重新開始" in `hud.ts` (not committed) made the comparison fail at
  all five checkpoints.
- `main` against this branch: identical.
- `node --test scripts/*.test.mjs` (includes the new `web-i18n.test.mjs` and the
  import-direction test) and `tsc --noEmit` in `web/`: pass. The full check is in
  the pull request body.

## Questions
