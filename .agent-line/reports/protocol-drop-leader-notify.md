---
item: protocol-drop-leader-notify
result: done
---
## Summary

The runtime no longer has a leader notification of its own. The `became_leader`
event is the only source.

- `internal/core/quorum.go`: `NotifyLeaderElected` is gone from
  `QuorumEventNotifier` and `noOpNotifier`.
- `internal/core/member.go`: the shim call is gone.
- `internal/core/test_util_test.go`: `MockNotifier` has no `leaderElectedCh`.
- `TestLeaderElection` and `TestObserverSeesElection` wait up to one second for
  a `became_leader` event, with the existing `recordingObserver.waitCount`.

Two leftovers are outside the item's scope and stay: the `notifier` field of
`Member` is now written but never read, and the test helper
`waitForChannelReceive` has no caller.

## Tests run

- `go test -race -count=3 ./internal/core` passes.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
