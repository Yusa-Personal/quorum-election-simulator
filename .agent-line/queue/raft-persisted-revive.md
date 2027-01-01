---
id: raft-persisted-revive
status: ready
created: 2026-12-30T19:02:00+08:00
dependsOn: [protocol-persist-raft, web-member-revive]
merge: runner
---
## Goal

Step 2 of 4 for durable Raft state and safe member revival, tracked as issue
#157 under issue #90. This file is the whole scope; the issues are background.

`protocol-persist-raft` added `protocol.Persist` and `Protocol.RestoreNode` and
proved Raft's persisted-state revival safe in the deterministic engine. Wire
those into the live runtime in `internal/core` so each member records durable
state synchronously before sending messages, and `Quorum.ReviveMember` can
safely revive stopped or halted Raft members from their persisted state.

Scope:

- `internal/core/member.go`:
  - Accept a durable-state writer (for example a per-member persisted slot or
    store callback) when constructing a `Member`.
  - Handle `case protocol.Persist:` in `Member.apply` synchronously before any
    later `Send` in the same output slice, writing a defensive copy of
    `o.State`.
  - Preserve the lock-order invariant documented in `quorum.go`: `Member.apply`
    runs under `m.mu` and must **never** acquire `q.mu`. Protect each member's
    persisted byte slot with its own lightweight mutex (leaf lock, never
    calling out while held) or equivalent lock-safe slot so `Quorum` can read
    persisted state cleanly without inverting `q.mu` -> `m.mu`.
- `internal/core/quorum.go`:
  - Maintain per-member durable bytes across the lifetime of the `Quorum`,
    surviving member stops and revives.
  - Update `Quorum.ReviveMember(id int) bool` to allow revival whenever
    `q.proto.FreshRevive || q.proto.RestoreNode != nil` (instead of checking
    `FreshRevive` alone). Keep `raft.Protocol().FreshRevive` set to `false`
    (do **not** flip it to `true`) so `TestProtocolContractViews` from
    `web-member-revive` stays green until `web-raft-revive` generalizes the
    contract.
  - When `q.proto.RestoreNode != nil`, wait for the stopped member's goroutine
    to exit and drain its inbox (as `member-revive` already does), read a
    defensive copy of that member's persisted bytes, and construct the
    replacement node via `q.proto.RestoreNode(id, allMemberIDs, state)`. If
    `RestoreNode` returns an error, leave the member stopped and return `false`
    without emitting `revived` or starting a goroutine.
  - When `q.proto.RestoreNode == nil` and `q.proto.FreshRevive` is true, keep
    constructing the replacement node via `q.proto.NewNode(id, allMemberIDs)`.
  - Reviving a Raft member that halted after `MaxElectionFailures` or was killed
    restores its persisted `(Term, VotedFor)` with `halted = false` and
    `electionFailures = 0`, provided at least one other member is still alive
    and the quorum has not ended or been stopped.
- `internal/core` and `internal/sim` tests:
  - Add Raft live-runtime tests on `MockTimer` covering persisted-state
    revival, double-vote prevention across kill and revive, reviving a Raft
    member killed before its first `Persist` output (`nil` persisted bytes
    restoring cleanly as a fresh Term-0 Follower), halted-member revival, and
    leader kill-and-revive rejoining cleanly as Follower.
  - Add a concurrent race stress test under Raft exercising `ReviveMember`,
    `KillMember`, `Snapshot`, and `Size`.
  - Update `internal/sim/session_test.go`: `member-revive` asserted that
    `Session.Revive` does nothing under Raft; update that assertion to verify
    that Raft revives safely with persisted state, and keep a test verifying
    that a protocol with `FreshRevive == false && RestoreNode == nil` still
    refuses revive.
  - Update `internal/core/revive_test.go`: in `TestReviveRefused`, the case
    "FreshRevive is false" runs Raft and expects a refusal. Run that case on a
    stand-in protocol with neither `FreshRevive` nor `RestoreNode`. Every other
    case and test in that file stays, `TestFreshReviveByProtocol` included.

## Acceptance criteria

1. In a `MockTimer` Raft test, a follower votes for candidate A in term T, is
   stopped via `KillMember`, and is revived via `ReviveMember` (which returns
   true):
   - Immediately after revival its status reports Follower at term T.
   - A `RequestVote` from candidate B in term T is rejected.
   - A duplicate `RequestVote` from candidate A in term T is granted
     idempotently.
2. Reviving a Raft member killed before it ever emitted `Persist` (`nil`
   persisted bytes) returns true and restores a fresh Term-0 Follower cleanly.
3. In a `MockTimer` Raft quorum, killing the current leader and reviving it
   returns true; the revived member rejoins as Follower at its persisted (or
   higher) term and follows the new leader without disrupting the cluster.
4. A Raft member that halted after `MaxElectionFailures` while other members
   remain alive can be revived via `ReviveMember`, returns as Follower with its
   persisted term and `Failures == 0`, `Halted == false`, and emits `revived`
   followed by its initial `status`.
5. `ReviveMember` still returns false and changes nothing, with no event, when
   both `FreshRevive` is false and `RestoreNode` is nil, when `RestoreNode`
   returns an error, when the ID is unknown, when the member is alive, when no
   member is alive, before `Start`, or after the quorum has ended or been
   stopped. Each case has a test. `raft.Protocol().FreshRevive` remains `false`.
6. `Persist` runs strictly before `Send` in `Member.apply`: a test verifies
   that by the time a `RequestVote` or granted `RequestVoteReply` is observed
   by the networker, the sender's durable slot already holds the updated state.
7. Concurrent `ReviveMember`, `KillMember`, `Snapshot`, and `Size` stress tests
   under Raft pass under `-race -count=10` without data races or deadlocks.
8. `internal/sim/session_test.go` verifies `Session.Revive` under Raft (also
   while paused) and verifies refusal on a stand-in protocol with neither
   `FreshRevive` nor `RestoreNode`.
9. Bully revival and all existing tests (including `TestProtocolContractViews`)
   pass unmodified apart from the updated Raft expectations in
   `internal/sim/session_test.go` and `internal/core/revive_test.go` and new
   test additions.
10. The full check of `docs/night-runner.md` section 4.1 passes. The pull
    request shows the result of the core and sim tests under `-race -count=10`.

## Out of scope

- Cluster-level checkpoint export/import (`cluster-checkpoint`).
- Web UI click-to-revive on Raft and `event_contract_test.go` `REVIVE_MODE`
  generalization (`web-raft-revive`).
- A `revive` command for `play`.
- `readme.md`, `docs/architecture.md`, and `docs/decisions.md`.
