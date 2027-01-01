---
id: web-raft-revive
status: ready
created: 2026-12-30T19:05:00+08:00
dependsOn: [raft-persisted-revive, web-hud-disclosure]
merge: runner
---
## Goal

Step 4a of 4 for durable Raft state and safe member revival, tracked as issue
#157 under issue #90. This file is the whole scope; the issues are background.

`raft-persisted-revive` enabled safe Raft member revival in the Go runtime,
restoring each revived member's persisted `(Term, VotedFor)`. Expose that on
the page so clicking a stopped Raft cat revives it from its persisted state,
generalize the Go-to-TypeScript revive contract from a boolean to a three-way
mode, and update the documentation.

Scope:

- `web/src/protocols/types.ts`, `raft.ts`, `bully.ts`, `neutral.ts`:
  - Remove `FRESH_REVIVE` from `raft.ts` and `bully.ts` and replace the boolean
    capability introduced by `web-member-revive` with a three-way
    `ReviveMode = "none" | "fresh" | "persisted"`:
    - `web/src/protocols/raft.ts`: `export const REVIVE_MODE = "persisted" as const;`
      and `reviveMode: REVIVE_MODE`.
    - `web/src/protocols/bully.ts`: `export const REVIVE_MODE = "fresh" as const;`
      and `reviveMode: REVIVE_MODE`.
    - `web/src/protocols/neutral.ts`: `reviveMode: "none" as const`.
  - Update Raft's view to handle `revived` in `feed(e)` with a Raft-specific
    recovery line distinct from Bully's fresh return, and to use the
    click-to-revive legend tip.
- `internal/core/event_contract_test.go`:
  - Update `TestProtocolContractViews` (replacing the `FRESH_REVIVE` check) to
    derive each registered Go protocol's revive mode (`"fresh"` when
    `p.FreshRevive`, `"persisted"` when `p.RestoreNode != nil`, `"none"`
    otherwise; fail if a protocol sets both) and compare it against
    `export const REVIVE_MODE = "..." as const;` in
    `web/src/protocols/<name>.ts`.
- `scripts/web-protocols.test.mjs`:
  - Update existing `FRESH_REVIVE` assertions to test `REVIVE_MODE` and
    `reviveMode` across Raft, Bully, and neutral views, and add coverage for
    Raft's `revived` feed line in both languages.
- `scripts/web-member-revive.test.mjs` (added by `web-member-revive`):
  - It imports `FRESH_REVIVE` from both views and expects that Raft revives
    nobody, writes no `revived` line and keeps the plain tip. Update only those
    expectations to `REVIVE_MODE` and to Raft's new behaviour. What it checks for
    Bully, the neutral view and `ClusterState` stays.
- `web/src/main.ts`, `web/src/scene/mochi.ts`, `web/src/i18n/zh-Hant.ts`,
  `web/src/i18n/en.ts`:
  - Allow clicking, hovering, and showing the pointer cursor on a stopped cat
    whenever `view.reviveMode !== "none"` and at least one member in the
    cluster is still alive (`state.aliveCount > 0`), so stopped Raft cats are
    now revivable just like Bully cats while the neutral view and fully stopped
    clusters remain unclickable.
  - On a stopped Raft cat's `.member-label`, set a subtle localized `title`
    tooltip indicating that clicking restores its persisted state (updated on
    language switch), without adding any clutter to the top card. In
    `web/src/scene/mochi.ts`, pass `canRevive` into `updateLabel` and include
    it in `this.labelKey` so `raft.member.reviveTitle` is shown only while the
    stopped cat is actually revivable (`!m.alive && canRevive`), reverting to
    the normal title when every member is down (`aliveCount === 0`).
- `readme.md` and `docs/architecture.md`:
  - Document `protocol.Persist`, `Protocol.RestoreNode`, and Raft persisted-state
    revival, replacing the earlier note that Raft cannot revive stopped
    members.

Text (may be adjusted in review):

| Where | zh-Hant | en |
| --- | --- | --- |
| Raft feed, `revived` (`raft.log.revived`) | 成員 {member} 從持久化狀態恢復 | Member {member} recovered from persisted state |
| Stopped Raft label tooltip (`raft.member.reviveTitle`) | 成員 {id} · Term {term}（點一下從持久化狀態恢復） | Member {id} · Term {term} (click to recover from persisted state) |

## Acceptance criteria

1. In a browser run of five Raft members (both static WASM site and
   `quorum serve`): clicking a stopped cat revives it, the cat wakes with the
   existing motion, the Raft feed logs `raft.log.revived` in the current
   language, and the revived member keeps its term (no term regression).
2. A stopped member shows the pointer cursor and hover highlight whenever
   `view.reviveMode !== "none"` and `state.aliveCount > 0` (true for Raft and
   Bully; false for neutral view and when every member is down). Dragging from
   a stopped member does not revive it.
3. Under Raft, a stopped cat's label `title` shows the persisted-recovery hint
   in the active language while the cat is revivable, reverts to the normal
   title when every member is down (`aliveCount === 0`), and updates on live
   language switch; under Bully and neutral views, the label `title` does not
   claim persisted recovery.
4. `TestProtocolContractViews` passes and fails when `REVIVE_MODE` in either
   `raft.ts` or `bully.ts` disagrees with the Go protocol definition; the pull
   request shows that negative check once.
5. Node tests (`scripts/web-protocols.test.mjs`,
   `scripts/web-member-revive.test.mjs`, `scripts/web-i18n.test.mjs`,
   `scripts/web-import-direction.test.mjs`) cover `REVIVE_MODE` / `reviveMode`
   for Raft, Bully, and neutral views and the Raft `revived` feed line in both
   languages.
6. Every statement added or updated in `readme.md` and `docs/architecture.md`
   matches the merged code.
7. The full check of `docs/night-runner.md` section 4.1 passes. Browser
   screenshots at 375 px and 1280 px in both languages showing a stopped Raft
   cat and its persisted-state recovery in the feed go under `Unresolved` for
   the owner.

## Out of scope

- Checkpoint save/restore/export/import UI and `localStorage` persistence
  (`web-checkpoint`).
- New 3D art or custom revival animations.
- Raft log replication (L2).
- `docs/decisions.md` and `docs/visualizer-preview.png`.
