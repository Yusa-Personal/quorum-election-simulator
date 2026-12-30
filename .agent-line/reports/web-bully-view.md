---
item: web-bully-view
result: done
---
## Summary

Bully has its own view in place of the neutral one.

- `web/src/protocols/bully.ts` holds the view: roles, legend, feed, packet
  styles and the stats coordinator, highest live ID and running count. It names
  no term, vote or majority and offers no split vote.
- Both dictionaries have 15 new `bully.*` keys with the item's text.
- New packet style `crown`: a small three-point crown in the palette's crown
  colour. It flies as the heart does. `crownBadgeGeometry` is in
  `web/src/scene/shapes.ts`, next to the heart's shape. The legend has a matching
  icon, smaller and simpler than the leader's crown.
- Every view has a `stopLeaderKey` for the stop button. Raft and the neutral
  view keep `hud.killLeader`.
- `web/src/style.css`: from 641 px, the empty spacer of a control row gives up
  most of its gaps. Without this the zh-Hant stop button ended 12 px from the
  card's border instead of 21 px.

## Tests run

- `scripts/web-protocols.test.mjs` and `scripts/web-packet-style.test.mjs`: new
  tests for the lookup, stats, poses, feed, legend, stop labels and packet
  styles, with the text in both languages. No existing test changed.
- The replay harness against the base commit: identical in both languages.
- Raft's HUD boxes against the base commit at 320, 375, 641 and 1280 px, in both
  languages, running and paused: the same, except the roster digits at 641 px in
  zh-Hant, whose widths differ by 1/64 px.
- Playwright scripts outside the repository, on the static build. With the real
  simulation, the coordinator was member 4, and after the stop button member 3
  with 3 as the highest live ID. With a fake one, at 375 and 1280 px and with a
  live language switch: texts, clipping, card margins, countdown rings and the
  crown in flight.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
