---
id: protocol-persist-raft
status: ready
created: 2026-12-30T19:01:00+08:00
dependsOn: [member-revive]
merge: runner
---
## Goal

Step 1 of 4 for durable Raft state and safe member revival, tracked as issue
#157 under issue #90. This file is the whole scope; the issues are background.

`member-revive` allows a stopped member to return with fresh state under Bully,
but refuses Raft because a Raft member that forgets its current term or vote
can vote twice in one term and violate Election Safety. Add a pure persistence
seam to `internal/protocol`, emit durable state updates from Raft strictly
before outbound messages, and verify crash-and-revive safety deterministically
in `internal/engine`.

Scope:

- `internal/protocol/node.go`:
  - Add output `Persist{State []byte}` (`func (Persist) isOutput() {}`) with a
    doc comment stating that the runtime must record `State` durably before
    executing any subsequent output in the same slice (in particular `Send`).
  - Add optional `RestoreNode func(id int, members []int, state []byte) (Node, error)`
    on `Protocol`. It is nil for stateless protocols such as Bully and non-nil
    for protocols with durable state such as Raft. Passing an empty or nil
    `state` constructs a fresh initial node; passing malformed non-empty bytes
    returns a clear error rather than panicking.
- `internal/core/raft` (`output.go`, `node.go`, `protocol.go`, and new cases in
  `internal/core/raft/node_test.go`):
  - Define Raft's durable state (`term` and `votedFor`) and serialize it
    deterministically to opaque `[]byte` (JSON with fixed fields `term` and
    `votedFor`, keeping the opaque `[]byte` boundary forward-compatible with
    future log replication). Keep `internal/core/raft` free of `time`,
    `math/rand`, `sync`, logging, and repo imports outside `internal/protocol`.
  - Add `Persist` to `raft.Output` and translate it to `protocol.Persist` in
    `protocol.go`, preserving order.
  - Emit `Persist` strictly **before** any `Send` whenever `term` or `votedFor`
    changes:
    - `OnElectionTimeout` (new term and self-vote).
    - `onRequestVote` (stepping up to a higher term and/or granting a vote).
      When both `term` and `votedFor` change in one `onRequestVote` call,
      coalesce them into a single `Persist` emitted before `Send`. Do not emit
      `Persist` on an idempotent duplicate vote where neither `term` nor
      `votedFor` changed.
    - `onAppendEntries`, `onRequestVoteReply`, and `onAppendEntriesReply` when a
      higher term causes `becomeFollower` to update `term` and clear `votedFor`.
      In particular, `onRequestVoteReply` and `onAppendEntriesReply` MUST still
      emit `Persist` when `reply.Term > n.term` even though they emit no `Send`.
    - Do **not** emit `Persist` on same-term heartbeats (`onAppendEntries` with
      `args.Term == n.term`) or on `OnQuorumCheck` step-downs where `term` and
      `votedFor` do not change.
  - Implement `RestoreNode(id, members, state)` on `raft.Protocol()`:
    - When `len(state) == 0`, return a fresh node identical to `NewNode`.
    - Otherwise decode into pointer fields (`Term *int`, `VotedFor *int`) so
      missing fields (such as `{}` or `{"term": 2}`) are rejected rather than
      silently defaulting `votedFor` to `0` (member 0).
    - Validate that `term >= 0` and
      `votedFor == noVote || votedFor == id || slices.Contains(members, votedFor)`
      (matching `raft.NewNode`, which allows `members` to omit `id`).
    - Reconstruct `Node` with the persisted `term` and `votedFor` and reset
      volatile fields (`role = Follower`, `leaderID = noVote`,
      `electionFailures = 0`, `halted = false`, empty `votes` and `contacted`).
    - Return an error on invalid JSON, missing fields, or out-of-range values.
- `internal/engine` (`engine.go`, `trace.go`, `engine_test.go`, `raft_test.go`,
  `testdata/raft_3_members.golden`):
  - Add `RecordKind` constants `Persisted` (`"persisted"`) and `Revived`
    (`"revived"`), and add `State []byte` on `engine.Record` (populated with a
    defensive copy for `Persisted`).
  - Define exact deterministic `Trace.Encode()` output:
    - `Persisted`: `<at> <member> persisted state=%q` (with `string(r.State)`;
      `encoding/json` on a fixed struct
      ``{Term int `json:"term"`; VotedFor int `json:"votedFor"`}`` is
      deterministic).
    - `Revived`: `<at> <member> revived`.
  - Handle `protocol.Persist` in `runner.apply` synchronously in output order
    before any following `Send`: store a defensive copy of `o.State` on the
    member (`m.persisted`) and record `Record{Kind: Persisted, State: copy}`.
  - Update `internal/engine/testdata/raft_3_members.golden` for the new `Persisted` records;
    `testdata/bully_3_members.golden` must remain unchanged.
  - Add `Revive{AtMs int64, Member int}` and `Config.Revives []Revive`, with
    `Config.validate()` rejecting `AtMs < 0` or `Member < 0 || Member >= Members`.
  - Queue `Config.Stops` before `Config.Revives` (both before `eventStart`), so
    when a `Stop` and a `Revive` share the same `AtMs`, tie-breaking is
    deterministic (`Stop` runs first, then `Revive`).
  - Track `m.started` on each engine `member` (set by both `eventStart` and
    `eventRevive`) and ignore `eventStart` when `m.started` is already true, so
    scheduling `Stop{AtMs: 0}` and `Revive{AtMs: 0}` for the same member never
    calls `Start()` twice.
  - Handle `eventRevive` in `runner.handle` before the `if m.stopped` short-circuit:
    - Do nothing (no record) if the member is not stopped, or if the protocol
      has neither `RestoreNode != nil` nor `FreshRevive`.
    - When `RestoreNode != nil`, construct the replacement node with a defensive
      copy of `m.persisted` (returning the error from `Run` if `RestoreNode`
      fails, and updating `Run`'s doc comment in `internal/engine/engine.go` to
      document that `RestoreNode` errors also propagate); otherwise construct
      via `NewNode`.
    - Clear `m.stopped`, mark `m.started = true`, disarm and bump generation
      counters (`set`) on all of the member's timers so stale queued fires from
      before the stop cannot fire after revival, record `Revived`, update
      `m.status` (recording `StatusChanged` if it changed), and run
      `r.apply(m, m.node.Start())`.

## Acceptance criteria

1. `raft.Node` unit tests verify:
   - Every transition that mutates `term` or `votedFor` emits a `Persist`
     strictly before any `Send` in its output slice.
   - `onRequestVote` with a higher term that also grants the vote emits a
     single `Persist` containing both the new term and the granted `votedFor`.
   - Same-term heartbeats, idempotent repeat votes, and `OnQuorumCheck`
     step-downs emit no `Persist`.
   - `RestoreNode` round-trips persisted `(term, votedFor)`, resets volatile
     fields to a clean Follower, accepts empty/nil bytes as a fresh node,
     accepts a valid self-vote even when `members` omits `id`, and returns an
     error on corrupt JSON, missing `term`, missing `votedFor`, negative `term`,
     or unknown `votedFor`.
2. Engine tests (`internal/engine/engine_test.go`) verify:
   - `Persist` stores a defensive copy (mutating the emitted slice afterwards
     does not corrupt stored state) and is recorded before subsequent
     `MessageSent` records.
   - `Config.validate()` rejects invalid `Revives`.
   - Reviving a stopped member discards stale pre-crash timer fires, leaves
     running members unaffected, and does nothing when the protocol has neither
     `RestoreNode` nor `FreshRevive`.
   - Scheduling `Stop{AtMs: 0}` and `Revive{AtMs: 0}` for the same member runs
     `Stop` then `Revive` deterministically and calls `Start()` only once (no
     double-start from the queued `eventStart`).
   - A member that halted via `protocol.Halt` can be revived by `Revive` when
     the protocol supports revival.
3. Deterministic Raft safety tests (`internal/engine/raft_test.go`) verify:
   - Across 1,000 seeds for 3, 5, and 7 members with scheduled `Stops` and
     `Revives` (including leader crashes and voter crashes), both
     `checkOneLeaderPerTerm` and a new `checkNoDoubleVotePerTerm` pass with
     zero violations. `checkNoDoubleVotePerTerm` counts **both** candidate
     self-votes (`request_vote` from `r.Member` in `r.Info.Term`) and granted
     `vote_reply` records (`r.Member` voting for `r.Message.To` in
     `r.Info.Term`), verifying no `(member, term)` votes for two distinct
     candidates across crashes and revives.
   - Trace ordering check: for every Raft `request_vote` or granted `vote_reply`
     `MessageSent` record, the member's latest prior `Persisted` record already
     reflects that `(term, votedFor)` (ensuring Persist-before-Send while
     allowing idempotent duplicate votes that emit no second `Persist`).
   - Negative check: a test protocol wrapping Raft that revives with empty
     state (`nil`, forgetting `votedFor`) is caught by `checkNoDoubleVotePerTerm`
     or `checkOneLeaderPerTerm`.
   - Breakpoint test: stopping a member immediately after it persists a vote
     (or after `Persist` before its reply arrives) and reviving it preserves
     its term and vote so a competing candidate in the same term is rejected.
4. `testdata/bully_3_members.golden` is unchanged; `testdata/raft_3_members.golden`
   differs only by the expected `persisted` records.
5. Every existing test passes unmodified, apart from `raft_3_members.golden`
   and test additions.
6. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Live runtime changes (`internal/core/member.go`, `internal/core/quorum.go`),
  `internal/sim`, HTTP routes, WASM bindings, and web UI.
- Raft log replication (L2) and disk-backed WAL storage.
- `readme.md`, `docs/architecture.md`, and `docs/decisions.md`.
