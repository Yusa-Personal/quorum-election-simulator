---
id: web-protocol-view
status: ready
created: 2026-12-24T00:10:00+08:00
dependsOn: [architecture-i18n]
merge: owner
---
## Goal

Plan step P0-7 of the multi-protocol work, tracked as issue #98 under
issue #90. This file is the whole scope; the issues are background. The
decisions behind it are in the multi-protocol entry of `docs/decisions.md`.

The HUD and the feed carry Raft concepts directly, and a second protocol needs
them to come from a module per protocol. In `web/src/ui/hud.ts` these are the
subtitle, the stats (`STAT_KEYS`, the `.stats` cells, `update`), the legend
(`LEGEND_KEYS` and the `.legend-cols` markup) and the split-vote button with
its tooltip. In `web/src/main.ts` they are the feed lines in the `switch` of
`onEvent`. Raft stays the only protocol, and nothing on the page changes.

Scope:

- New `web/src/protocols/types.ts`: `ProtocolView` with
  - `id` and `subtitleKey`;
  - `stats(state)` and `legend[]`;
  - `feed(e)`, which returns `{key, params, tone}` or `null`;
  - `scenarios`: whether split vote is offered, the keys of its button and
    tooltip, and `canRun(state)`.

  The view returns dictionary keys and parameters, never resolved text: the HUD
  resolves them again when the language changes (`bindTexts`, `applyLang`).
  Feed lines are the exception, as today: a line is resolved once, when it is
  written, and keeps that language.
- New `web/src/protocols/raft.ts` (the Raft view) and
  `web/src/protocols/index.ts` (lookup by id, Raft as the default). They import
  only from `sim/` and `i18n/`, as `../i18n/index` and not `../i18n`, which the
  import-direction test would misread.
- `web/src/ui/hud.ts`: takes the view's subtitle, stats, legend and scenario
  data as constructor data. `ui/` does not import `protocols/`, types included,
  so `hud.ts` declares the shape it needs. The SVG icons, the markup, the class
  names and the `data-k` and `data-action` names stay in `hud.ts`. The
  split-vote button is enabled only when the view offers it and `canRun(state)`
  is true.
- `web/src/main.ts`: wires the Raft view and logs through `view.feed`. These
  stay in `main.ts`: the `log.newRound` and `log.connectFailed` lines, the
  sparkles on `became_leader`, and the guard that writes no `stopped` line for
  a member that has halted.
- `web/src/i18n/zh-Hant.ts` and `en.ts`: exactly these 17 keys move, in both
  dictionaries, with their text unchanged. The new key is `raft.` followed by
  the old key without a leading `hud.` (`hud.legend.voteYes` becomes
  `raft.legend.voteYes`, `role.leader` becomes `raft.role.leader`):
  - `hud.subtitle`;
  - `hud.stat.majority`, `hud.votes`;
  - `hud.splitVote`, `hud.splitVote.title`;
  - `hud.legend.requestVote`, `hud.legend.voteYes`, `hud.legend.voteNo`,
    `hud.legend.heartbeat`;
  - `role.leader`, `role.candidate`, `role.follower`;
  - `log.electionStarted`, `log.voteGranted`, `log.becameLeader`,
    `log.lostQuorum`, `log.halted`.

  Every other key is a shared shell key and keeps its name, also where the Raft
  view uses it: for example `role.down`, `hud.stat.term`, `hud.stat.leader`,
  `hud.leader.electing`, the legend lines for the member states, `log.stopped`
  and `log.quorumEnded`.
- `ROLE_TEXT` in `web/src/ui/hud.ts` and `ROLE_LABEL` in
  `web/src/scene/mochi.ts`: only the renamed role keys change.
- `scripts/web-i18n.test.mjs`: only the renamed keys change.
- `scripts/web-import-direction.test.mjs`: `ALLOWED` gains
  `protocols: ['sim', 'i18n']`, and `'.'` may import `protocols`. No other
  folder may.
- New `scripts/web-protocols.test.mjs`. The full check runs it before `npm ci`
  and through Node's type stripping. It imports `./ts-resolve.mjs` first and
  the TypeScript source dynamically, as `scripts/web-hud.test.mjs` does. The
  view modules therefore use no enum and no parameter property, and import no
  package.

## Acceptance criteria

1. The replay harness (`scripts/i18n-replay/`, recorded `events.json`) gives
   captures identical to the base commit at every checkpoint, in both
   languages: one pair with `&lang=zh-Hant` and one with `&lang=en` added to
   the default page URL, passed as the second argument of `replay.mjs`. If
   generated markup makes whitespace differ, the pull request shows the
   normalized comparison and the raw diff.
2. Switching the language still updates every text except the feed lines
   already written, and later feed lines use the new language: a scratch copy of
   `replay.mjs` that clicks `data-action="lang"` once at each checkpoint before
   the capture gives captures identical to the base commit. The copy is not
   committed.
3. `web/src/ui/`, `web/src/scene/` and `web/src/scenery/` contain no key of a
   Raft feed line, legend message line, subtitle, majority stat or split-vote
   text, and do not read `state.majority` or `state.canSplitVote`. Only
   `web/src/protocols/raft.ts`, `web/src/sim/` and the dictionaries do. The
   pull request lists the grep. The role keys in `ROLE_TEXT` and `ROLE_LABEL`
   are the allowed exception.
4. The `web-state`, `web-hud`, `web-hop` and `web-cats` tests in `scripts/`
   pass unmodified.
5. `scripts/web-import-direction.test.mjs` passes with the new folder rule.
6. `scripts/web-protocols.test.mjs` asserts, in both languages, that the Raft
   view's feed output for each of the 7 logged event types
   (`election_started`, `vote_granted`, `became_leader`, `lost_quorum`,
   `halted`, `stopped`, `quorum_ended`) resolves to the text the base commit
   shows, written out in the test, with the same parameters and tone, and that
   `feed` returns `null` for the other event types. The recording has no
   `lost_quorum`, `halted` or `quorum_ended`, so this test is the only proof
   for those three.
7. Clicks on kill leader and pause still call `kill` and `pause` as the harness
   asserts, and the split-vote button is enabled in the same states as before
   (test on `canRun`). A second scratch copy of `replay.mjs`, not committed,
   shows that the HUD follows `canRun` when nothing else it displays changes:
   `status` events that change only `failures` take the button from enabled to
   disabled and back to enabled, while the term and every displayed role stay
   the same. The pull request shows its output.
8. Both dictionaries have identical keys, the 17 keys above exist only under
   `raft.`, no key is added or removed, and `scripts/web-i18n.test.mjs` passes.
   The pull request shows that every text is unchanged under the renaming, in
   both languages.
9. The full check of `docs/night-runner.md` section 4.1 passes. Screenshots at
   375 and 1280 px, in both languages, go under Unresolved for the owner.

## Out of scope

- Packets and member poses: `web/src/scene/packets.ts`,
  `web/src/scenery/kit.ts`, and `web/src/scene/mochi.ts` beyond the renamed
  keys. That is `web-protocol-scene`.
- Moving the HUD roster's role names into the view.
- Changes to the `ClusterState` API or to the unions in
  `web/src/sim/events.ts`.
- New or changed text, and changes to `scripts/i18n-replay/`.
- Choosing a view from `quorum_started` or `?protocol=` (issue #105).
- `docs/architecture.md`; `architecture-protocols` updates it.
