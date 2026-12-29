---
item: bully-runtime
result: done
---
## Summary

Bully is in the protocol registry, so `play`, `serve` and the session can run
it. Raft stays the default.

- `internal/protocol/registry/registry.go` returns `bully`.
- `bully.Protocol` declares `Roles`, `MessageKinds` and `Events`. The package
  doc no longer says that the package is not registered.
- `internal/core/member.go` logs `Member N: Started <Name> Node` with the
  protocol's name, first letter in upper case. Raft's line is unchanged.
- `web/src/protocols/bully.ts` holds only `ROLES` and `MESSAGE_KINDS`, for the
  contract test. `index.ts` does not import it, so the page shows a Bully
  cluster in the Raft view.
- Bully's rules and timer values are unchanged.

## Tests run

- `internal/core/bully_runtime_test.go`, on `MockTimer` with five members: the
  highest live member leads and the others name it, through the kills of members
  4 and 3; the last member leads alone, without `halted`, until it is killed;
  `SplitVote` returns false and changes nothing; the start line.
- `internal/sim/session_test.go`: `quorum_started` names `bully`, and the first
  `clock` event after `election_started` has the slowed factor.
- `internal/core/event_contract_test.go` has samples for `bully`. With
  `web/src/protocols/bully.ts` removed once, not committed,
  `TestProtocolContractViews/bully` failed.
- `go test -race -count=3 ./internal/core ./internal/sim` passed.
- `play --protocol bully` elected a coordinator, and `GET /api/events` of
  `serve --protocol bully` began with `"protocol":"bully"` (output in the pull
  request body).
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
