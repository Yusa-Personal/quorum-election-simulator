---
id: protocol-drop-leader-notify
status: ready
created: 2026-12-24T00:12:00+08:00
dependsOn: [protocol-select]
merge: runner
---
## Goal

Plan step P0-10 of the multi-protocol work, an optional step, tracked as
issue #101 under issue #90. This file is the whole scope; the issues are
background.

After `protocol-runtime-node`, `NotifyLeaderElected` of `QuorumEventNotifier`
(`internal/core/quorum.go`) is a leader concept left in the runtime as a marked
shim: `Member.apply` calls it for a `became_leader` `Notify`. Only two tests
consume it, through `MockNotifier.leaderElectedCh`. The `became_leader` event
already carries the same information. This step waits for `protocol-select`
because the items before it edit the same files.

Scope:

- `internal/core/quorum.go`: remove the method from `QuorumEventNotifier` and
  from `noOpNotifier`.
- `internal/core/member.go`: remove the shim call.
- `internal/core/test_util_test.go`: remove `leaderElectedCh` and the method
  from `MockNotifier`.
- `internal/core/core_test.go` `TestLeaderElection`: create the quorum with
  `NewQuorumWithOptions` and a `recordingObserver` (defined in
  `internal/core/observer_test.go`), and take the leader ID from a
  `became_leader` event.
- `internal/core/observer_test.go` `TestObserverSeesElection`: take the leader
  ID from the `became_leader` event.

## Acceptance criteria

1. `QuorumEventNotifier` has no `NotifyLeaderElected`, and neither that name
   nor `leaderElectedCh` occurs in any Go file.
2. The two tests wait up to one second for a `became_leader` event instead of
   the notification, fail when none comes, and otherwise assert the same thing:
   - `TestLeaderElection`: exactly one leader, and the member the event names
     has the leader role;
   - `TestObserverSeesElection`: the event has a majority of votes, and every
     later check still uses the leader ID. Only the comparison of the event's
     member with the notified ID goes, because its second source is gone.
3. All other tests are unmodified.
4. No event and no log line changes, apart from the debug line
   `[NoOpNotifier] Leader elected: …`, which goes with its method.
5. `go test -race -count=3 ./internal/core` passes (a flakiness guard; these
   tests use sleeps).
6. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Remove `NotifyMemberRemoved` or `NotifyQuorumEnded`.
- Change the `became_leader` event or when it is emitted.
- Change the front end or the documentation.
