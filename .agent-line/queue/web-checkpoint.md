---
id: web-checkpoint
status: ready
created: 2026-12-30T19:06:00+08:00
dependsOn: [cluster-checkpoint, web-raft-revive]
merge: runner
---
## Goal

Step 4b of 4 for durable Raft state and breakpoint recovery, tracked as issue
#157 under issue #90. This file is the whole scope; the issues are background.

`cluster-checkpoint` exposed `SimSource.checkpoint()` and `SimSource.restore(json)`
over both the Go HTTP server and the WebAssembly runtime, and
`web-hud-disclosure` created an on-demand Settings / Playback popover. Add a
compact Checkpoint / Recovery section inside that popover so users running a
persisted-state protocol (Raft) can save a breakpoint to `localStorage` across
page reloads, restore or clear the saved breakpoint, and export/import
checkpoint JSON files — with zero new always-visible chrome on the top status
card or bottom dock.

Scope:

- `web/src/sim/checkpoint-store.ts` (new pure, DOM-free helper):
  - Encapsulates versioned, protocol-scoped `localStorage` persistence
    (key `quorum.checkpoint.v1.<protocol>` storing `{ savedAt, json }`),
    accepting a `Storage`-like object so it is unit-testable in Node without a
    DOM.
  - Handles missing storage, quota/security exceptions, and corrupt stored
    values cleanly (returning `null` / `{ ok: false }` instead of throwing).
- `web/src/ui/hud.ts`, `web/src/style.css`, `web/src/main.ts`,
  `web/src/i18n/zh-Hant.ts`, `web/src/i18n/en.ts`:
  - Pass `supportsCheckpoint: boolean` on `HudView` (set in `main.ts` /
    `ProtocolView` from `reviveMode === "persisted"`, so `ui/` still never
    imports `protocols/`).
  - Extend `HudActions` with async checkpoint callbacks (`saveCheckpoint`,
    `restoreSavedCheckpoint`, `clearSavedCheckpoint`, `exportCheckpoint`,
    `importCheckpoint(json: string)`).
  - Inside the Settings / Playback popover, render a compact **Checkpoint /
    Recovery** section only when `view.supportsCheckpoint` is true (hidden for
    Bully and neutral views). `Hud.setView(view)` MUST dynamically show or hide
    this section and refresh the saved-checkpoint indicator for the active
    protocol (needed for `quorum serve --protocol bully`, where `Hud` is built
    with the default view before `quorum_started` arrives):
    - `Save checkpoint`: calls `source.checkpoint()` and writes the JSON
      checkpoint to `localStorage` via `checkpoint-store.ts`.
    - `Restore saved`: enabled when a saved checkpoint exists for the current
      protocol; loads it from `localStorage` and calls `source.restore(json)`.
      Reloading the page MUST **not** silently overwrite a fresh cluster from
      `localStorage`; instead, when a saved checkpoint exists for the active
      protocol, the Settings / Playback popover shows a subtle saved indicator
      and enables `Restore saved` so recovery is explicit and unsurprising.
    - `Clear saved`: enabled/visible when a saved checkpoint exists; removes it
      from `localStorage`.
    - `Export JSON`: calls `source.checkpoint()` and downloads
      `quorum-<protocol>-checkpoint.json`.
    - `Import JSON`: opens a hidden file picker (`accept="application/json,.json"`),
      rejects files larger than 1 MB before parsing, reads the chosen file as
      text, calls `source.restore(json)`, and resets the `<input>`'s
      `.value = ""` after each import attempt so re-importing the same file
      still triggers `change`.
    - Guard/disable the checkpoint action buttons while an async
      `checkpoint()` or `restore()` promise is in flight to prevent overlapping
      operations.
    - A compact inline status/feedback line inside the popover showing whether
      a saved checkpoint is present (with formatted timestamp) and surfacing
      validation, oversized-file, or storage errors clearly in the active
      language without crashing or disrupting the live simulation.
  - Add zero new always-visible rows or buttons to the top status card or the
    bottom dock.
  - Keep every new label, button, status message, and error message in both
    `zh-Hant.ts` and `en.ts` using dotted lowerCamelCase keys, updating live on
    language switch.
- `readme.md` and `docs/architecture.md`:
  - Document `GET /api/checkpoint`, `POST /api/restore`, `quorumSim.checkpoint`,
    `quorumSim.restore`, browser `localStorage` breakpoint recovery, and JSON
    checkpoint export/import.

## Acceptance criteria

1. Under Raft (both static WASM site and `quorum serve`):
   - Opening the Settings / Playback popover shows the Checkpoint / Recovery
     section; the always-visible top card and bottom dock add no new rows.
   - Saving a checkpoint persists it to `localStorage` and enables `Restore saved`
     and `Clear saved`.
   - Reloading the page starts a fresh cluster normally (never silently
     overwriting it from `localStorage`), keeps the subtle saved-checkpoint
     indicator in the Settings / Playback popover, and clicking `Restore saved`
     restores the saved cluster size and persisted terms/votes without term
     regression.
   - Clicking `Export JSON` downloads a valid JSON checkpoint file, and
     importing that file via `Import JSON` restores the cluster.
   - Importing a malformed JSON file, an oversized file (> 1 MB), or a
     checkpoint with wrong version/protocol displays an inline error in the
     popover and leaves the running cluster intact; re-selecting the same file
     triggers import again.
   - Clicking `Clear saved` removes the stored checkpoint and disables
     `Restore saved`.
2. Under Bully (`?protocol=bully` and `quorum serve --protocol bully`, where
   `Hud.setView` switches after `quorum_started`) and unknown/neutral protocols,
   the Checkpoint / Recovery section is not shown in the popover.
3. Switching language with `EN` / `中` updates all Checkpoint / Recovery
   headings, buttons, saved status, and error messages live.
4. Node tests cover `checkpoint-store.ts` (save/load/clear, protocol scoping,
   corrupt JSON, missing/throwing storage) and `web-i18n.test.mjs`,
   `web-hud.test.mjs`, `web-import-direction.test.mjs` all pass.
5. Every statement added to `readme.md` and `docs/architecture.md` matches the
   merged code.
6. The full check of `docs/night-runner.md` section 4.1 passes. Browser
   screenshots at 375 px and 1280 px in both languages with the Settings
   popover open (showing the Checkpoint / Recovery section in Raft, saved
   state, and an inline import-error state) go under `Unresolved` for the
   owner.

## Out of scope

- Automatic background `localStorage` writes on every Raft heartbeat or event
  (explicit save + explicit reload restore avoids browser storage thrashing and
  keeps startup predictable).
- Server-side or cloud database persistence: browser storage stays 100%
  client-side and free on Cloudflare Pages (`localStorage` + JSON
  export/import), leaving room for optional future IndexedDB or local SQLite
  (`quorum serve`) backends behind the same `Checkpoint` seam.
- Raft log replication (L2).
- `docs/decisions.md` and `docs/visualizer-preview.png`.
