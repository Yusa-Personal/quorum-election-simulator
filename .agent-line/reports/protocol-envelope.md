---
item: protocol-envelope
result: done
---
## Summary

- The message envelope now lives in the new package `internal/protocol`
  (`internal/protocol/message.go`). It defines `type MessageType string` and
  `type Message struct{ From, To int; Type MessageType; Payload any }`, and it
  imports nothing.
- `internal/core/raft/message.go` declares `Message = protocol.Message` and
  `MessageType = protocol.MessageType` as aliases. The four `Msg*` constants are
  now the strings `"RequestVote"`, `"RequestVoteReply"`, `"AppendEntries"` and
  `"AppendEntriesReply"`. The payload structs did not move. `raft` imports only
  `internal/protocol`.
- `internal/core/quorum.go` (`Networker`, `DirectNetworker`,
  `observedNetworker`, the inbox map), `internal/core/member.go` (`Member.Inbox`,
  `NewMember`, `newMember`) and `messageEvent` in `internal/core/observer.go`
  now use `protocol.Message`. No non-test file in `internal/core` outside
  `raft/` names `raft.Message`.
- `docs/architecture.md`: the package diagram gains `internal/protocol`, with
  edges from `core` and `raft`. The package list and the rules-table row now say
  that `raft` imports only `internal/protocol`. Nothing else in the
  documentation changed.
- The only visible difference is the "Dropped message" warning in
  `DirectNetworker.SendTo`. With `%v` it now prints the type name (for example
  `RequestVote`) instead of an integer (for example `10`). `messageEvent` builds
  its event from the payload type, so message event JSON is unchanged.

## Tests run

- `go list` shows that `internal/protocol` has no imports and that
  `internal/core/raft` imports only `internal/protocol`.
- `go test -race ./...` passes with no test file changed. A verbose run of
  `TestEventContract*`, `TestObserverSeesElection` and
  `TestLatencyDelaysDelivery` passed.
- The full check of `docs/night-runner.md` section 4.1 ran on the tip and is in
  the pull request body.

## Questions
