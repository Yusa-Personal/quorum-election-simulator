---
item: web-protocol-select
result: done
---
## Summary

The page takes its view from the `protocol` of each `quorum_started`, and the
static site passes `?protocol=` to WebAssembly.

- New `web/src/protocols/neutral.ts`: the view of a protocol without its own.
  `protocolView(id)` returns it for an unknown ID, and Raft's without one.
  `ownView(id)` finds only a protocol's own view; `main.ts` uses it for the view
  before the first event and for the feed line about a missing view.
- `web/src/protocols/shared.ts` holds the leader cell and the member states of
  the legend, which Raft and the neutral view share.
- Views have a `name` and a `memberTitleKey`, and the roster uses the view's
  `pose`. A view without a split vote has no texts for it.
- `Hud.setView` changes the subtitle, stats, legend, split-vote button, status
  line and roster in place. The HUD is not built again, so the clock state, the
  feed, the listeners and the observed title card stay, and `onLangChange` is
  unchanged.
- `web/src/main.ts` leaves out the `stopped` line of a halted member only if the
  view has a line for `halted`; the neutral view has none.
- `.stats` has one equal column per cell; four cells keep their widths.

Until `web-bully-view` lands, Bully gets the neutral view and the feed line that
the page has no view for it.

## Tests run

- `scripts/web-protocols.test.mjs`: the lookup for a known, a missing and an
  unknown ID, and the neutral view's stats, poses, packets, feed and legend.
- The replay harness against the base commit, in both languages, without a
  parameter and with `?protocol=raft`: only the protocol name in the status line
  differs. The column widths of `.stats` are the same at 375 and 1280 px.
- Playwright scripts outside the repository: the static build with
  `?protocol=bully`, an unknown name and none; `serve` with each protocol, with
  and without a parameter; and a fake source that changes from Raft to an
  unknown protocol and back (results in the pull request body).
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
