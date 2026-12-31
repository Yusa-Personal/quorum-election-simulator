---
id: cluster-checkpoint
status: ready
created: 2026-12-30T19:03:00+08:00
dependsOn: [raft-persisted-revive]
merge: runner
---
## Goal

Step 3 of 4 for durable Raft state and breakpoint recovery, tracked as issue
#157 under issue #90. This file is the whole scope; the issues are background.

`raft-persisted-revive` keeps per-member durable state inside a running
`Quorum`, which is lost when the server restarts or the browser tab reloads.
Add a serializable cluster checkpoint format and wire `Checkpoint` and `Restore`
through `internal/core`, `internal/sim`, `internal/web`, `cmd/wasm`, and
`web/src/sim/source.ts` so the next UI item (`web-checkpoint`) can save and
restore breakpoints across reloads and export/import JSON files.

Scope:

- `internal/core` (`checkpoint.go` or `quorum.go`):
  - Define a versioned JSON checkpoint struct:
    ```go
    const CheckpointVersion = 1

    type Checkpoint struct {
        Version  int            `json:"version"`
        Protocol string         `json:"protocol"`
        Members  int            `json:"members"`
        States   map[int][]byte `json:"states"`
    }
    ```
    where `States` maps member IDs (`0..Members-1`, encoded in JSON as string
    keys `"0"`, `"1"`, ... with standard base64 values for `[]byte`) to their
    opaque persisted bytes (defensive copies). A missing or empty entry for a
    valid member ID means fresh initial state; any key `< 0` or `>= Members`
    MUST be rejected with an error.
  - Add a helper
    `ValidateCheckpoint(proto *protocol.Protocol, cp Checkpoint, minMembers, maxMembers int) error`
    that checks: `cp.Version == CheckpointVersion`, `proto != nil && proto.RestoreNode != nil`,
    `cp.Protocol == proto.Name`, `cp.Members` in `[minMembers, maxMembers]`,
    no out-of-range member ID (`< 0` or `>= cp.Members`) in `cp.States`, and
    that `proto.RestoreNode(id, allIDs, cp.States[id])` succeeds for every `id`
    in `0..cp.Members-1`.
  - Add `NewQuorumFromCheckpoint(cp Checkpoint, timer Timer, opts Options) (*Quorum, error)`
    as the error-returning constructor that `Session.Restore` uses: it validates
    `cp` via `ValidateCheckpoint` (using `opts.Protocol` or `defaultProtocol()`),
    seeds each member's durable slot with a defensive copy of `cp.States[i]`,
    and constructs each member via `proto.RestoreNode` so malformed checkpoints
    return an error cleanly and never panic. (Keep `NewQuorumWithOptions`
    focused on fresh clusters, without unvalidated checkpoint state.)
  - Add `Quorum.Checkpoint() (Checkpoint, error)` that returns an error when
    `q.proto.RestoreNode == nil`, and otherwise snapshots defensive copies of
    every member's durable bytes safely without deadlocking against `m.mu`
    (works both while running and while paused). Populate `Checkpoint.Protocol`
    from `q.proto.Name` (not `q.protocol`, which is `""` when `Options.Protocol`
    was `nil`, as in `NewQuorum`).
- `internal/sim/session.go`:
  - Add `Session.Checkpoint() (core.Checkpoint, error)`: returns the current
    cluster's checkpoint, or a clear error if the session has not started a
    cluster yet, is closed, or runs a protocol with `RestoreNode == nil`.
  - Add `Session.Restore(cp core.Checkpoint) error`:
    - Rejects (returning an error and changing nothing) when `!s.started`
      (before `Start()`), when `s.closed`, or when `s.protocol.RestoreNode == nil`.
    - Validates `cp` synchronously against the session's protocol and
      `[MinMembers, MaxMembers]` via `core.ValidateCheckpoint` before touching
      the running cluster.
    - Hands the restore request to `s.run()` and waits on a reply channel
      (selecting on `<-s.done` / `<-s.stopped` so a concurrent `Close()` never
      deadlocks) until `s.run()` has retired the old quorum and installed the
      new quorum from `core.NewQuorumFromCheckpoint`. Thus an immediate
      `Snapshot()` or `Checkpoint()` after `Restore` returns `nil` always sees
      the restored cluster.
    - Updates `s.members = cp.Members`, keeps the current paused state, closes
      any open slow window, and emits a fresh `quorum_started`, initial member
      `status` events at the restored terms, and a `clock` event if closing an
      open slow window changed the effective factor (matching `Restart`).
    - A subsequent `Session.Restart(...)` (or automatic restart after every
      member stops) starts a **fresh** cluster with empty initial states and
      never re-applies the previous checkpoint.
- `internal/web/server.go`, `web/src/sim/source.ts`, and
  `internal/web/command_contract_test.go`:
  - Add `GET /api/checkpoint`: returns `200 OK` with `application/json`
    encoding of `s.session.Checkpoint()`, or `409 Conflict` when no checkpoint
    is available (for example stateless protocols like Bully or before a
    cluster starts).
  - Add `POST /api/restore`:
    - `goBodyFields` in `internal/web/command_contract_test.go` parses only an
      inline anonymous `var body struct { ... }` decoded via
      `json.NewDecoder(r.Body).Decode(&body)`, and `tsPosts` parses only
      `post("/api/...", { ... });` with an object literal. Therefore decode:
      ```go
      var req struct {
          Checkpoint string `json:"checkpoint"`
      }
      ```
      unmarshal `req.Checkpoint` into `core.Checkpoint`, and pass it to
      `s.session.Restore(cp)`. Return `400 Bad Request` with a clear text error
      on missing/invalid wrapper body, malformed checkpoint JSON, or failed
      `Session.Restore` validation, and `204 No Content` on success. Sending
      the raw JSON string inside `{"checkpoint": "<raw JSON string>"}` ensures
      malformed user-imported JSON reaches Go for identical validation across
      HTTP and WASM while matching `goBodyFields` and `tsPosts` cleanly.
  - In `web/src/sim/source.ts`, add `checkpoint(): Promise<string>` and
    `restore(json: string): Promise<void>` to `SimSource`, `QuorumSimApi`,
    `ServerSource`, and `WasmSource`:
    - In `ServerSource`, `checkpoint()` calls a module-level `get("/api/checkpoint")`
      helper (rejecting on non-2xx) and returns the JSON response text;
      `restore(json)` calls `const res = await post("/api/restore", { checkpoint: json });`
      and rejects with a descriptive `Error` if `!res || !res.ok`. Keep `post()`
      returning `Promise<Response | null>` (catching network errors as today) so
      existing fire-and-forget `void post(...)` callers (`kill`, `restart`,
      `pause`, etc.) never trigger unhandled promise rejections. Keep `fetch(`
      out of `ServerSource`, and avoid using the bare lowercase word `post` in
      strings inside `ServerSource` because `command_contract_test.go` counts
      all `\bpost\b` matches in the class body.
    - In `WasmSource`, `checkpoint()` and `restore(json)` await `quorumSim.checkpoint()`
      and `quorumSim.restore(json)` and reject cleanly when `quorumSim` is not
      ready or returns an error.
  - Update `TestCommandContractRoutes` in `internal/web/command_contract_test.go`
    to also read `get("<path>")` calls in `ServerSource` (handling both
    `return get("/api/checkpoint");` and `await get("/api/checkpoint");`) so
    `GET /api/checkpoint` is verified end-to-end alongside `EventSource` and
    `post` without weakening any existing route or JSON-field check.
- `cmd/wasm/main.go`:
  - Expose `quorumSim.checkpoint()` returning a JS `Promise<string>` and
    `quorumSim.restore(json)` returning a JS `Promise<void>` in the `api` map.
  - When `session == nil` (before `start`), return a rejected JS `Promise`.
  - Run `session.Checkpoint()` and `session.Restore(cp)` off the JS callback on
    a goroutine and resolve/reject the returned JS `Promise` (rejecting on
    invalid JSON or validation errors) so the single-threaded `js/wasm` runtime
    can never deadlock waiting on `q.Stop()` or `s.mu`. Release the temporary
    `js.Func` executor right after `Promise.New(...)` returns to avoid leaking
    callbacks.

## Acceptance criteria

1. `internal/core` tests verify:
   - `Quorum.Checkpoint()` captures persisted Raft state accurately (including
     terms and votes), populates `Protocol: "raft"` even when constructed via
     `NewQuorum` (`Options.Protocol == nil`), and returns defensive copies.
   - `Quorum.Checkpoint()` returns an error for Bully (`RestoreNode == nil`).
   - `ValidateCheckpoint` rejects wrong version, wrong protocol, member count
     out of range, out-of-range member IDs (`< 0` or `>= Members`), and corrupt
     member state bytes, while accepting missing/empty entries as fresh state.
   - `NewQuorumFromCheckpoint` initializes every member at its persisted
     `(Term, VotedFor)` so a restored voter rejects a competing candidate in
     the same term, and a subsequent `Checkpoint()` or `ReviveMember`
     immediately after restore (before any new `Persist` fires) still preserves
     the restored member states.
2. `internal/sim` tests verify:
   - Under Raft, `Session.Checkpoint()` followed by `Session.Restart` (or
     stopping members) and `Session.Restore(cp)` restores the saved cluster
     size and every member's persisted term and vote without term regression,
     emitting `quorum_started` and restored `status` events; an immediate
     `Snapshot()` and `Checkpoint()` after `Restore` returns `nil` both reflect
     the restored cluster.
   - `Session.Restore` works while the session clock is paused (keeping paused
     state and closing any open slow window).
   - A `Session.Restart` after `Session.Restore` starts a fresh cluster with
     empty initial states (term 0) rather than re-applying the checkpoint.
   - `Session.Restore` rejects before `Start`, after `Close`, and on malformed
     or wrong-protocol checkpoints without disrupting the currently running
     cluster; a `-race` test exercises `Restore` racing with `Close` without
     deadlocking.
   - Under Bully, `Session.Checkpoint()` and `Session.Restore(...)` return an
     error cleanly.
3. `internal/web` server tests verify:
   - `GET /api/checkpoint` returns valid JSON under Raft and `409` under Bully.
   - `POST /api/restore` accepts `{"checkpoint": "<JSON from GET /api/checkpoint>"}`
     and responds `204`.
   - `POST /api/restore` returns `400` for missing `checkpoint` field, invalid
     inner JSON, wrong version, wrong protocol, out-of-range member count or
     ID, or corrupt member state bytes, leaving the running cluster intact.
4. `TestCommandContractWasm`, `TestCommandContractStartOptions`, and
   `TestCommandContractRoutes` pass, and removing either new route, field, or
   WASM command causes the corresponding contract test to fail.
5. `GOOS=js GOARCH=wasm go build ./cmd/wasm` compiles cleanly, and
   `npm run build` and `npm run build:pages` in `web/` succeed.
6. New core, sim, and web tests pass under `-race -count=10` without data races
   or deadlocks.
7. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Visible UI controls, popovers, or `localStorage` persistence (`web-checkpoint`).
- Checkpointing stateless protocols such as Bully.
- Server-side or cloud database persistence: production stays a free static
  Cloudflare Pages deployment, while the opaque `[]byte` / `Checkpoint` seam
  leaves room for optional future storage backends (such as IndexedDB in the
  browser or local SQLite for `quorum serve`) without changing
  `internal/protocol`, `internal/core/raft`, or `internal/engine`.
- CLI checkpoint commands for `play`.
- `readme.md`, `docs/architecture.md`, and `docs/decisions.md`.
