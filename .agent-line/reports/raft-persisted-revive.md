---
item: raft-persisted-revive
result: done
---
## Summary

Each `Member` now records every `protocol.Persist` output in a per-member
durable slot before it runs the next output of the same slice. The slots belong
to the `Quorum` and outlive stops and revives. A slot has its own leaf mutex, so
`Member.apply` still never takes the quorum's lock.

`Quorum.ReviveMember` restores the node with `RestoreNode` from a copy of that
state when the protocol has `RestoreNode`, and otherwise creates a new node when
`FreshRevive` is true. `raft.Protocol().FreshRevive` stays false.

The item lists draining the inbox before restoring. The restore runs first, once
the old goroutine has exited, so that a `RestoreNode` error leaves the inbox and
the count of running members unchanged.

The page does not offer a Raft revive yet (`web-raft-revive`), but the session
commands behind it, `POST /api/revive` and `quorumSim.revive`, now work under
Raft. `docs/architecture.md` is out of scope and still says that Raft allows no
revive.

## Tests run

- `go test -race -count=10 ./internal/core`: pass.
- `go test -race -count=10 ./internal/sim`, run as two processes that each took
  half of the tests: pass.
- New tests: `internal/core/revive_raft_test.go`, and the Raft and refusal cases
  in `internal/core/revive_test.go` and `internal/sim/session_test.go`.

The full check on the final commit is in the pull request.

## Questions
