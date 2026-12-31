---
id: web-member-revive
status: ready
created: 2026-12-30T12:01:00+08:00
dependsOn: [member-revive, web-bully-view, docs-bully]
merge: runner
---
## Goal

Plan step P1-6 of the multi-protocol work, the page half, tracked as issue #107
under issue #90. This file is the whole scope; the issues are background.

`member-revive` lets a stopped member start again where the protocol allows it.
Offer that on the page: under Bully, clicking a stopped cat brings it back. Under
Raft a stopped cat stays unclickable, as today.

Scope:

- `web/src/protocols`: each of `raft.ts` and `bully.ts` exports
  `FRESH_REVIVE`, true or false, and the view says whether a member can be revived
  and which tip the legend shows. Bully's view writes the `revived` feed line. The
  neutral view offers no revive.
- `internal/core/event_contract_test.go`: `TestProtocolContractViews` also compares
  `FRESH_REVIVE` with `Protocol.FreshRevive`.
- `web/src/main.ts`: the click, the pointer cursor and the hover.
- `web/src/scene/mochi.ts`: the hover also shows on a stopped member that can be
  revived.
- `web/src/ui/hud.ts` and both dictionaries: the tip, and the texts below.
- `readme.md` and `docs/architecture.md`: what a revive does, the control, the
  limitation for Raft and its reason, and the new command, route and event.

Text (may be adjusted in review):

| Where | zh-Hant | en |
| --- | --- | --- |
| Tip, where a member can be revived | 點一下成員讓它下線，再點一下讓它回來 · 拖曳旋轉視角 | Click a member to take it down, again to bring it back · drag to rotate the view |
| Feed, `revived` | 成員 {member} 回來了 | Member {member} is back |

The tip of the other views stays as it is.

## Acceptance criteria

1. In a browser run of five members with `?protocol=bully`: clicking member 4 stops
   it and member 3 becomes coordinator; clicking member 4 again brings it back, it
   becomes coordinator again, and the stats and the roster show so. This holds on
   the static site and with `serve --protocol bully`.
2. The revived cat wakes with the existing motion: eyes open, upright, fur in its
   own colour, and the label shows its role. No member is rebuilt.
3. A stopped member shows the pointer cursor and the hover only when a click would
   revive it. That is never so under Raft, in the neutral view, or when no member
   is alive. As today, both are updated when the pointer moves.
4. Dragging the view from a stopped member does not revive it.
5. The feed shows the line above once per revive, in the language of the page at that
   moment. Lines already written keep theirs, as today.
6. The tip follows the view and the language, and is not cut off at 375 and 1280 px
   in either language.
7. The contract test fails when `FRESH_REVIVE` differs from the Go value for either
   protocol; the pull request shows that failure once.
8. The Raft view is unchanged: the replay harness captures equal the base commit's
   in both languages.
9. Node tests cover the views' values, the feed line in both languages, and that a
   `status` with `alive` true after `stopped` makes the member live again in
   `ClusterState`. A test of `web-bully-view` that expects no line for `revived`
   is updated.
10. Every statement added to the two documents is checked against the merged code.
11. The full check of `docs/night-runner.md` section 4.1 passes. Screenshots at 375
    and 1280 px in both languages, with a member stopped and after its return, go
    under Unresolved for the owner.

## Out of scope

- A revive button, and reviving by keyboard or from the roster.
- A guard against a double click: the second click revives the member.
- New art or a new effect for the return.
- Changes to Go code other than the contract test.
- `docs/decisions.md` and `docs/visualizer-preview.png`.
