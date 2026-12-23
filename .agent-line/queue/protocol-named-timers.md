---
id: protocol-named-timers
status: ready
created: 2026-12-22T11:42:00+08:00
dependsOn: [protocol-node-interface]
merge: owner
---
## Goal

Plan step P0-3 of the multi-protocol work, tracked as issue #94 under
issue #90. This file is the whole scope; the issues are background.

The runtime owns three Raft timers, their intervals and the election randomization (internal/core/member.go:13-21, 43-47, 89-115). Here they become a table built from Raft's `TimerSpec` list, while `Member` still holds `*raft.Node`. The change is confined to timer mechanics.

Scope:

- `internal/core/member.go`:
  - **Timer table:** replace the three fields with a table holding one `ITimer` (one-shot) or `ITicker` (periodic) per declared name. The periodic timers are created stopped at `Run`, as today (internal/core/member.go:89-93). The `Countdown` timer is created and armed under `m.mu` before the initial events, as the election timer is today (internal/core/member.go:78-85): until `protocol-runtime-node` adds `Start()`, `Run` arms the timer the protocol's list marks `Countdown`, without naming it. The initial arm emits its `election_timer` after the `status` event, as today.
  - **Event loop:** read every timer channel directly. Use `reflect.Select` over a slice built once, or fixed slots with nil channels for unused ones; with fixed slots there are at least four (Bully will declare four), and `NewQuorumWithOptions` panics for a protocol that declares more timers than the slots hold. No forwarding goroutines, no `AfterFunc`.
  - **Duration:** `MinMs` when `MaxMs == MinMs`; otherwise `MinMs + rand.Intn(MaxMs-MinMs)` ms, the same formula as internal/core/member.go:20. Only a timer with `MaxMs > MinMs` draws a random number, so Raft draws exactly as often as today.
  - **Countdown events:** setting the `Countdown` timer emits `election_timer` with `durationMs`, and cancelling it emits `election_timer_stopped`, as at internal/core/member.go:148 and 151. Cancelling it always emits the event, whether or not the timer was still pending, as today.
  - **Stale fires:** a fire reaches the node only if, under `m.mu`, the timer is still armed by the same set call that scheduled it. Today a fire the loop has already received, or one left in a `MockTimer` channel, can reach the node after a reset. Dropping it is a deliberate change, and the pull request says so. The runtime also discards a value left in a timer's channel whenever it sets or cancels that timer, so a stale value cannot swallow the next fire.
  - **Legacy outputs** are executed through these table operations.
- `internal/core/quorum.go`: `SplitVote`'s "Run has started" check (internal/core/quorum.go:283, `m.electionTimer == nil`) becomes a `started` flag set under `m.mu`.

Line numbers refer to `main` at `d1d4f79`. Earlier items of this chain move them;
the named files and symbols are the reference.

## Acceptance criteria

1. `internal/core/member.go` declares no timer constant or Raft timer field. Every duration comes from `raft`'s timer list.
2. **Every existing test passes unmodified, with one exception.** In `internal/core/raft_protocol_test.go`, which `protocol-node-interface` added after this item was written, the helper `memberNotifications` sets the three timer fields and uses two of the timer constants. Only that timer setup changes, to build the timer table instead; every other line of the file, its assertions included, stays. The tests that prove nothing changed:
   - `internal/core/observer_test.go` `TestObserverSeesElection`: the initial `election_timer` is ≥1500 ms, and heartbeat messages flow;
   - `TestStopWaitsForStatusInFlight`, `TestStopBeforeRunPublishesNoLiveStatus`;
   - all of `internal/core/splitvote_test.go`, including the "started" eligibility and `TestSplitVoteConcurrent`;
   - `internal/core/core_test.go` `TestFailoverReElection` (election timers) and `TestQuorumLossTermination` (the quorum-check ticker);
   - `internal/sim/session_test.go` `TestDurationsAreSimulated`, `TestPauseSilencesSession`, `TestElectionSlowsClock`;
   - `internal/sim/clock_test.go`.
3. A new test shows each member's first events are still, in order, a `status` and then an `election_timer` (internal/core/member.go:84-85).
4. A new test with `MockTimer` shows a cancelled or replaced timer never reaches the node, including when the old deadline has already passed.
5. A new test shows a periodic timer keeps firing every interval after `SetTimer`, counting from the set call.
6. `go test -race -count=3 ./internal/core ./internal/sim` passes (a flakiness guard; the core tests use sleeps).
7. The pull request states the selection mechanism it chose and why.
8. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Change the node type, outputs, events or log text.
- Move the split vote.
