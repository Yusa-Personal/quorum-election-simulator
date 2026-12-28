---
id: web-protocol-select
status: ready
created: 2026-12-28T16:02:00+08:00
dependsOn: [bully-runtime]
merge: owner
---
## Goal

Plan step P1-4 of the multi-protocol work, tracked as issue #105 under
issue #90. This file is the whole scope; the issues are background.

`web/src/main.ts` always uses the Raft view and never passes a protocol to the
simulation. The page must take its view from the cluster it receives, and the
static site must pass `?protocol=` to WebAssembly. This step waits for
`bully-runtime` because criterion 2 needs a second protocol in the registry.

Scope:

- `web/src/main.ts`:
  - in WASM mode, pass the `protocol` URL parameter to `WasmSource`
    (`SourceOptions.protocol` exists);
  - on each `quorum_started`, choose the view from `e.protocol`: Raft's when the
    field is missing, the neutral view when no view has that ID;
  - before the first `quorum_started`, use the view that the parameter names in
    WASM mode if there is one, and Raft's otherwise.
- `web/src/protocols/`: a neutral view for a protocol without its own view.
  `protocolView(id)` returns it for an unknown ID instead of Raft's. It shows:
  - stats: the leader and the running count, which is never marked as a problem,
    without Term or a majority;
  - poses: the leader pose for `Leader`, the candidate pose for `Candidate`, the
    follower pose for any other role, with labels from new shared keys;
  - legend: the member states, and one message entry with the existing grey
    dot (icon `no`);
  - packets: always the neutral style;
  - feed: `election_started`, `became_leader`, `stopped` and `quorum_ended`,
    without Term or votes; no split vote.
- `ProtocolView` and `HudView` get what the page still takes from Raft:
  - the protocol's name, shown in the HUD status line after the source name
    (`Raft`; the neutral view shows the ID it was given);
  - the roster's role text, now `ROLE_TEXT` in `web/src/ui/hud.ts`, through the
    view's `pose`;
  - the key of a member label's title, now always `member.title` with the term
    in `web/src/scene/mochi.ts`; the neutral view uses `member.name`.
- `web/src/ui/hud.ts` and `web/src/style.css`: a split-vote button that the view
  does not offer is not rendered, and `.stats` fits any number of cells from two
  to four without an empty column.
- `web/src/i18n/index.ts`: if the HUD is built again, `onLangChange` returns a
  function that removes the listener; today it returns nothing.
- Both dictionaries: the new keys.

## Acceptance criteria

1. Without a parameter and with `?protocol=raft`, the replay harness captures
   (`scripts/i18n-replay/`) equal the base commit's at every checkpoint, in both
   languages, except for the protocol name in the status line. The pull request
   lists every difference `compare.mjs` prints. The computed column widths of
   `.stats` at 375 and 1280 px are unchanged.
2. On the static build, `?protocol=bully` gives a `quorum_started` with
   `protocol: "bully"` and the neutral view (Playwright).
3. With `serve --protocol bully` and no parameter, the page shows the neutral
   view; with plain `serve`, Raft's. In `serve` mode a `?protocol=` parameter
   changes nothing.
4. A `quorum_started` with an ID that has no view shows the neutral view, throws
   nothing, and adds one feed line saying that the page has no view for that
   protocol. A restart of the same cluster does not repeat the line. On the
   static site, an unknown `?protocol=` runs Raft, as `cmd/wasm` decides, and
   shows the Raft view.
5. When the view changes while the page is open, nothing of the old one is left:
   the subtitle, stats, roster, legend, split-vote button, packet styles and
   member labels are the new view's. The clock state, the connection state, the
   feed lines and whether the feed is open are kept. The page's controls still
   work, each click sends one command, and a later language switch updates every
   text once. If the HUD is built again, the old one's language listener is
   removed and the stage's `ResizeObserver` watches the new title card. A
   browser check shows this with a source that sends a Raft and then an unknown
   protocol's `quorum_started`.
6. Node tests cover `protocolView` for a known, a missing and an unknown ID, and
   the neutral view's stats, poses, packets and feed in both languages. The
   existing test that an unknown ID gives Raft's view changes accordingly; no
   other existing assertion is weakened or removed.
7. `web/src/ui/` and `web/src/scene/` name no `raft.` dictionary key, and
   `scripts/web-import-direction.test.mjs` passes unmodified.
8. The full check of `docs/night-runner.md` section 4.1 passes. Screenshots at
   375 and 1280 px in both languages, of the Raft view and of the neutral view,
   go under Unresolved for the owner. No text is cut off in them.

## Out of scope

- A protocol selector in the page (decision D3, "More than one protocol, Bully
  election second" in `docs/decisions.md`).
- Bully's own text, legend, stats and packets (`web-bully-view`).
- Changes to Go code, `web/index.html` or the replay harness.
- `readme.md` and `docs/architecture.md`; `docs-bully` updates them.
