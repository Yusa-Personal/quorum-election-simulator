---
id: protocol-runtime-node
status: ready
created: 2026-12-22T11:43:00+08:00
dependsOn: [protocol-named-timers]
merge: owner
---
## Goal

Plan step P0-4 of the multi-protocol work, tracked as issue #95 under
issue #90. This file is the whole scope; the issues are background.

After `protocol-named-timers`, `Member` still type-switches on Raft outputs (internal/core/member.go:139-179), stores `raft.Status` (internal/core/member.go:41, 183-187), and builds status and message events from Raft types (internal/core/observer.go:78-104). This step makes the runtime depend on `protocol.Node` only. Raft is chosen as the default in one place.

Scope:

- `internal/core/member.go`:
  - `node protocol.Node`;
  - `newMember` and `NewMember` keep their signatures and delegate to a constructor that takes a `*protocol.Protocol`. They pass the default, which a helper in `internal/core/quorum.go` returns, so `internal/core/member.go` does not import `raft`;
  - `apply` executes `Send` / `SetTimer` / `CancelTimer` / `Halt` and maps `Notify` to `core.Event` plus a log line at the given level;
  - a `became_leader` `Notify` also calls `NotifyLeaderElected` (a marked shim);
  - `Run` publishes the initial status, then applies `Start()`, which replaces the initial arm that `protocol-named-timers` put in `Run`. Each member's initial events are exactly one `status` and then one `election_timer`;
  - `Status()` returns `protocol.Status`.
- `internal/core/quorum.go`:
  - `Options.Protocol *protocol.Protocol`, where nil means `raft.Protocol()`;
  - `observedNetworker` uses `DescribeMessage`. One built without a describer uses Raft's, because `TestLatencyDelaysDelivery` builds it directly (internal/core/observer_test.go:99-112);
  - `Snapshot` uses the neutral status;
  - `SplitVote` reads neutral status fields and calls `OnTimer("election")`, so it stays Raft-specific until `protocol-scenarios`.
- `internal/core/observer.go`: `statusEvent` takes `protocol.Status`; `messageEvent` uses `MessageInfo`. The `Message*` and `EventType` constants stay, because the contract test parses them from this file (internal/core/event_contract_test.go:18-19, 57-94).
- `internal/core/core_test.go`: mechanical edits only.
- `internal/core/raft_protocol_test.go` (added by `protocol-node-interface`): compares `DescribeMessage` with a fixed table of expected kind, term and granted values, because `messageEvent` now uses `DescribeMessage` itself. For the same reason `TestRaftNotifyMatchesMemberEvents` compares the events that `Member.apply` emits for the adapter's outputs with a fixed table of expected events per step, taken from `main` before this change; its helper `memberNotifications` takes `[]protocol.Output`. The steps and the check that all six event types are covered stay.

Line numbers refer to `main` at `d1d4f79`. Earlier items of this chain move them;
the named files and symbols are the reference.

## Acceptance criteria

1. `internal/core/member.go` does not import `internal/core/raft`. In `internal/core/quorum.go` it is used only for the default protocol and in `SplitVote`.
2. `newMember`, `NewMember`, `NewQuorum` and `NewQuorumWithOptions` keep their signatures. `internal/sim`, `internal/service`, `internal/web` and `cmd` are unchanged.
3. These pass unmodified: `internal/core/observer_test.go`, which calls `newMember` at internal/core/observer_test.go:184; `internal/core/splitvote_test.go`; `internal/core/event_contract_test.go`; `internal/core/raft/node_test.go`; `internal/sim/*_test.go`; `internal/web/server_test.go`; `scripts/*.test.mjs`.
4. `internal/core/core_test.go` changes only in two mechanical ways, and the pull request shows the diff:
   - `Role` is compared as a string (`raft.Leader.String()`), for example at internal/core/core_test.go:31;
   - `ElectionFailures` is read as `Failures` (internal/core/core_test.go:216, 226).
5. A new test with a logrus hook drives a 1-member and a 3-member quorum. It shows the "Starting election", "Voted for", "Won election", "Becoming Follower", "Lost quorum", "Exceeded max election failures" and "Stopped." lines are byte-identical to the format strings of internal/core/member.go:159-200, at the same level and with no added logrus fields.
6. `protocol.Status` is compared with `!=` in `handleLocked`, so it stays comparable (compile-time).
7. The events of a 3-member run match an expectation written into a test: the set of event types and message kinds, and for each event type the set of fields that carry a non-zero value. The expectation is taken from `main` before this change.
8. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Remove the notifier.
- Change `SplitVote`'s semantics.
- Add a registry or flags.
- Change the front end.
