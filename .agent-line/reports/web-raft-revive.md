---
item: web-raft-revive
result: done
---
## Summary

A click on a stopped Raft cat brings the member back from its persisted state.
`REVIVE_MODE` (`"none"`, `"fresh"` or `"persisted"`) replaces the boolean
`FRESH_REVIVE`, and `TestProtocolContractViews` derives the mode of each Go
protocol from `FreshRevive` and `RestoreNode`. Raft has its own `revived` feed
line, the click-to-revive legend tip and its own label `title` while the stopped
cat can be revived.

The pointer cursor is now also evaluated every frame. Before, it stayed on a
stopped cat when the last live member stopped while the mouse rested.

`readme.md` and `docs/architecture.md` describe `protocol.Persist`,
`Protocol.RestoreNode` and the Raft revival.

The `title` attribute is set as the item says, but a mouse user does not see it:
`.labels` in `web/src/style.css` has `pointer-events: none`. The normal label
title already had this problem, and the item does not ask to change it.

`scripts/web-protocols.test.mjs` had no `FRESH_REVIVE` assertions to update, so
the ones for `REVIVE_MODE` and `reviveMode` are new.

## Tests run

- `TestProtocolContractViews` passes. With a wrong `REVIVE_MODE` in `raft.ts`,
  and then in `bully.ts`, it failed; both files were put back.
- `node --test scripts/*.test.mjs`: pass.
- In Chromium, on the static site and on `quorum serve`, with Raft and Bully and
  on the static site also the neutral view: click, drag, cursor, label `title`
  with a live language switch, feed line, and all members down. A revived
  follower kept its term. Hover was checked on the static site only.
- The Playwright tests in `web/e2e`: pass.

No committed test covers the choice of the label `title` or the cursor update in
the frame loop. The full check on the final commit is in the pull request.

## Questions
