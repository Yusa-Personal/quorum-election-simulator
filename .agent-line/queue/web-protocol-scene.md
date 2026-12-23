---
id: web-protocol-scene
status: ready
created: 2026-12-24T00:11:00+08:00
dependsOn: [web-protocol-view]
merge: owner
---
## Goal

Plan step P0-8 of the multi-protocol work, tracked as issue #99 under
issue #90. This file is the whole scope; the issues are background.

After `web-protocol-view`, the 3D scene still knows Raft:

- **Packets:** `PacketSystem` in `web/src/scene/packets.ts` keys its styles by
  Raft message kinds, and `spawn` silently draws nothing for an unknown kind.
- **Cats:** `Mochi` in `web/src/scene/mochi.ts` animates by Raft role names.
  Candidates hop, leaders wear the crown and carry the lamp, and followers show
  the countdown ring only while no leader exists. `ROLE_LABEL` names the roles.
- **Themes:** `Theme.onRole` in `web/src/scenery/kit.ts` is typed on `Role`. No
  theme implements it today.

This step maps kinds and roles through the protocol view. Raft looks exactly as
before.

Scope:

- `web/src/protocols/types.ts` and `raft.ts`:
  - `packetStyle(kind, granted)` returns a style id. An unknown kind gives the
    neutral style id;
  - `pose(role)` returns `"leader"`, `"candidate"` or `"follower"`, plus the
    dictionary key of the role's label.
- `web/src/scene/packets.ts`: styles keyed by style id, plus one neutral style
  for unknown kinds. Style ids describe the look, not the message (for example
  `letter`, `heart`, `pebble`, `dot`, `small-dot`, `neutral`). An id without a
  style is drawn in the neutral style; `spawn` no longer returns early.
- A new module in `web/src/scene/` that imports nothing and holds the style ids
  and the fallback to the neutral one, in the way `hop.ts` holds the hop
  timing. The Node tests run before `npm ci` and through type stripping, so
  they cannot import `packets.ts` or `mochi.ts`, which import `three` and use
  parameter properties.
- `web/src/scene/mochi.ts` and `web/src/scenery/kit.ts`: take a pose and a
  label key instead of a Raft role. The label is a key, not text, so that it
  follows a language switch as today. A stopped member stays `Down`, decided by
  `alive` and labelled `role.down`.
- `scene/` and `scenery/` do not import `protocols/`, and `protocols/` does not
  import them, types included. Each side declares the ids it uses, and `tsc`
  checks that they agree where an entry file passes them on.
- `web/src/main.ts` and `web/src/concepts.ts`: map the message kind to a style
  and the role to a pose through the Raft view. `concepts.ts` is the
  development page for themes; it calls `spawn`, `onRole` and `Mochi.update`
  itself.

## Acceptance criteria

1. The replay harness captures, including `.member-label` text and titles, are
   identical to the base commit at every checkpoint, in both languages: one
   pair with `&lang=zh-Hant` and one with `&lang=en` added to the default page
   URL, passed as the second argument of `replay.mjs`. A scratch copy of
   `replay.mjs`, not committed, that also captures the `class` of each
   `.member-label` and clicks `data-action="lang"` once at each checkpoint
   before the capture is identical too.
2. `web/src/scene/` and `web/src/scenery/` contain no Raft role name
   (`Follower`, `Candidate`, `Leader`, or the type `Role`) and no message kind
   name (`request_vote`, `vote_reply`, `heartbeat`, `heartbeat_reply`, or the
   type `MessageKind`), as a string, a key or a type. They do not read
   `MemberState.role`. The pull request lists the grep. The lower-case pose
   names, prose in comments, identifiers such as `leaderSigil`, and the colour
   names in `palette.ts` may stay.
3. `scripts/web-hop.test.mjs`, `scripts/web-cats.test.mjs` and
   `scripts/web-import-direction.test.mjs` pass unmodified.
4. A new test checks that the Raft view maps all four kinds, and both outcomes
   of `vote_reply`, to the five current styles, ignoring `granted` for the
   other kinds, and maps each Raft role to the pose and label key it shows
   today.
5. A new test checks that an unknown kind, and an unknown style id, resolve to
   the neutral style and never to nothing. A scratch check, not committed
   because the Node tests run before `npm ci`, shows that such a packet is
   drawn: after `npm ci` it loads `packets.ts` through Vite's `ssrLoadModule`,
   calls `spawn` on a `PacketSystem` with a real `THREE.Scene` once with the
   style of an unknown kind and once with an unknown style id, and each call
   adds one object in the neutral style to the scene. The pull request shows
   the script and its output.
6. The full check of `docs/night-runner.md` section 4.1 passes, including the
   type check of `concepts.ts`. A 1280 px screenshot of an election goes under
   Unresolved for the owner. So do the packet looks, the hop, the crown, the
   lamp and the countdown ring, which the harness does not capture.

## Out of scope

- The HUD, the feed, the legend and the dictionaries; `web-protocol-view` did
  them. No dictionary key or text changes.
- New packet art beyond the neutral style.
- Theme changes.
- Changes to the unions in `web/src/sim/events.ts` or to `ClusterState`.
- Choosing a view from `quorum_started` or `?protocol=` (issue #105).
- `docs/architecture.md`; `architecture-protocols` updates it.
