---
item: protocol-runtime-node
result: done
---
## Summary

`internal/core` now runs its members on `protocol.Node`. Raft is chosen as the
default in one place, `defaultProtocol` in `internal/core/quorum.go`.

- `member.go` no longer imports `raft`. `NewMember` and `newMember` keep their
  signatures and delegate to `newProtocolMember`, which takes a
  `*protocol.Protocol`. `apply` executes `Send`, `SetTimer`, `CancelTimer`,
  `Notify` and `Halt`. A `Notify` becomes a log line and a `core.Event`, and
  `became_leader` still calls `NotifyLeaderElected`.
- `Run` publishes the initial status and then applies `Start()`.
- `Options.Protocol` selects the protocol; nil means Raft.
- `observedNetworker` describes messages with the protocol's
  `DescribeMessage`, and with Raft's when it was built without one.
- `SplitVote` stays Raft-specific and says so in its comment.
- `core_test.go` has only the two mechanical edits the item allows.

## Tests run

- New `internal/core/member_run_test.go`: the events and the log lines of whole
  Raft runs, a stub protocol passed through `Options.Protocol`, and the refusal
  of a protocol with too many timers.
- `raft_protocol_test.go` compares with fixed tables instead of the old code.
- `TestRaftRunEvents` and `TestRaftRunLogLines` were also run, with the same
  expected values, on a copy of the base commit's code, and passed there 30
  times with `-race`. The fixed event table of `TestRaftNotifyMatchesMemberEvents`
  was printed by the base commit's `Member.apply` for the same steps.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
