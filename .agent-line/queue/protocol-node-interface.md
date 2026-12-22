---
id: protocol-node-interface
status: ready
created: 2026-12-22T11:41:00+08:00
dependsOn: [protocol-envelope]
merge: runner
---
## Goal

Plan step P0-2 of the multi-protocol work, tracked as issue #93 under
issue #90. This file is the whole scope; the issues are background.

`Member` holds a concrete `*raft.Node` and calls `OnElectionTimeout`, `OnHeartbeatTick` and `OnQuorumCheck` by name (internal/core/member.go:30, 104-113). The outputs also name Raft timers (internal/core/raft/output.go:9-18). This step defines the neutral interface and implements it for Raft as an adapter, without changing the Raft domain or its 22 tests.

Scope:

- `internal/protocol/node.go`:
  - `type TimerName string`;
  - `Node{ Start() []Output; OnMessage(Message) []Output; OnTimer(TimerName) []Output; Status() Status }`;
  - `Status{ID int; Role string; Term, LeaderID, Failures int; Halted bool}`, which must be comparable;
  - `Output` with `Send{Msg Message}`, `SetTimer{Name TimerName}`, `CancelTimer{Name TimerName}`, `Halt`, `Notify{Event string; Peer, Term, Votes, Failures, Contacted int; Log string; Level Level}`;
  - `type Level int` with `Info` (the zero value), `Warn` and `Error`, declared in `internal/protocol`. The package imports only the standard library, and no logging package;
  - `TimerSpec{Name TimerName; MinMs, MaxMs int64; Periodic, Countdown bool}`. A fixed duration has `MaxMs == MinMs`; otherwise the runtime draws one from `[MinMs, MaxMs)`;
  - `MessageInfo{Kind string; Term int; Granted bool}`;
  - `Protocol{Name string; Timers []TimerSpec; NewNode func(id int, members []int) Node; DescribeMessage func(Message) MessageInfo}`.
- `internal/core/raft/protocol.go`, the adapter, exported as `func Protocol() *protocol.Protocol` with `Name: "raft"`:
  - **Timers:** `election` {1500, 3000, Countdown}, `heartbeat` {500, 500, Periodic}, `quorum-check` {2000, 2000, Periodic}, from internal/core/member.go:13-21.
  - **`Start`** returns `SetTimer{election}`.
  - **`OnTimer`** dispatches to the existing methods.
  - **Output translation:**
    - `ResetElectionTimer` → `SetTimer{election}`;
    - `StopElectionTimer` → `CancelTimer{election}`;
    - `StartHeartbeats` → `SetTimer{quorum-check}`, `SetTimer{heartbeat}`, in the order of internal/core/member.go:153-154;
    - `StopHeartbeats` → `CancelTimer{heartbeat}`, `CancelTimer{quorum-check}`;
    - notifications → `Notify` with the log text and level of internal/core/member.go:159-176. `Notify.Event` is the string value of the `core.EventType` that internal/core/member.go:158-176 emits for that output (the constants of internal/core/observer.go:9-21), and `Notify` sets exactly the fields that event sets there;
    - `Halted` → `Notify`, then `Halt`.
  - **`DescribeMessage`** mirrors internal/core/observer.go:93-102.
- New `internal/core/raft/protocol_test.go`.
- New `internal/core/raft_protocol_test.go`, comparing `DescribeMessage` with `messageEvent` on sample messages. It also asserts that each translated `Notify.Event` equals the string of the matching `core.EventType` constant, for every output that notifies.

Line numbers refer to `main` at `d1d4f79`. Earlier items of this chain move them;
the named files and symbols are the reference.

## Acceptance criteria

1. `internal/core/raft/node_test.go` is unchanged and passes.
2. A table test shows that every legacy output translates to the outputs and order listed above.
3. `OnTimer("election" | "heartbeat" | "quorum-check")` returns the translated outputs of the matching legacy method. An unknown name returns nil.
4. Each `Notify.Log` and `Notify.Level` equal the text and level internal/core/member.go:159-176 logs for the same values (test).
5. For each of the four payload types, `DescribeMessage` gives the same kind, term and granted values as `messageEvent` in internal/core/observer.go (core test).
6. The `internal/protocol` package doc states the timer rules:
   - re-setting a name replaces the timer;
   - cancelling an unarmed timer leaves it unarmed (the runtime still reports a cancel of the `Countdown` timer);
   - the runtime never delivers a cancelled or replaced timer;
   - durations are milliseconds and the runtime picks the random value.
7. No runtime file changes, so `internal/core` non-test files, `sim`, `web` and `cmd` are untouched.
8. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Change `raft.Node`'s methods or rules.
- Add a quorum interface.
- Wire the adapter into `Member`.
