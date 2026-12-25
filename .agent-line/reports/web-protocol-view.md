---
item: web-protocol-view
result: done
---
## Summary

The Raft text of the HUD and the feed now comes from a view module. Raft is
still the only protocol, and the page shows the same as before.

- New `web/src/protocols/`: `types.ts` (`ProtocolView`), `raft.ts` (the Raft
  view) and `index.ts` (`protocolView(id)`, Raft as the default). The view
  returns dictionary keys and parameters, never resolved text.
- `web/src/ui/hud.ts` takes the subtitle, stats, legend and split-vote data as
  a constructor argument and declares the shape it needs. The icons, markup,
  class names and `data-k` names stay there.
- `web/src/main.ts` writes feed lines through `view.feed`. The new-round and
  connection-failed lines, the sparkles and the guard for a halted member's
  `stopped` line stay there.
- 17 keys moved under `raft.` in both dictionaries, texts unchanged.
- `scripts/web-import-direction.test.mjs` knows the new folder.

## Tests run

- New `scripts/web-protocols.test.mjs`: view lookup, the feed line of each
  logged event in both languages, `null` for the others, `canRun`, and the
  stat cells.
- The replay harness against the base commit, in both languages: identical at
  all five checkpoints. A scratch copy that switches the language at each
  checkpoint: identical in both languages.
- A second scratch copy: the split-vote button follows the failure counts alone
  (enabled, disabled, enabled), as on the base commit.
- A scratch script compared both dictionaries with the base commit: 59 keys
  before and after, no text changed.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
