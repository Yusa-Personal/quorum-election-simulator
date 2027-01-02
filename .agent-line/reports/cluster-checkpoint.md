---
item: cluster-checkpoint
result: done
---
## Summary

`core.Checkpoint` is a versioned JSON form of what every member last persisted.
`Quorum.Checkpoint` reads it under the durable slots' own locks only, and
`NewQuorumFromCheckpoint` validates one and builds a cluster from it.
`Session.Checkpoint` and `Session.Restore` use them for the running cluster, and
`GET /api/checkpoint`, `POST /api/restore`, `quorumSim.checkpoint`,
`quorumSim.restore` and the two `SimSource` methods expose them. The page shows
nothing new.

`Session` creates the restored cluster before it stops the running one, so a
failed restore changes nothing. Every later restart is fresh.

Choices the item leaves open:

- `NewQuorumFromCheckpoint` has no size parameter, so it refuses more than 1024
  members. `Session` still enforces its own limits.
- Members that persisted nothing are left out of `states`.
- A restart still pending when a restore is carried out is dropped. Otherwise it
  would replace the restored cluster at once.
- `POST /api/restore` also answers 400 when the session is closed.

Raft's `RestoreNode` accepts any term of 0 or more, so an imported term at the
maximum integer overflows at the next election. The item asks for no upper bound.

## Tests run

- New tests in `internal/core/checkpoint_test.go`,
  `internal/sim/checkpoint_test.go` and `internal/web/checkpoint_test.go`, run
  with `go test -race -count=10`: pass.
- Each new route, JSON field, TypeScript call and WASM command removed in turn:
  the matching contract test failed each time, and the source was put back.
- The built page in Chromium: a checkpoint taken from `quorumSim`, a restart with
  3 members and a restore brought back 5 members with the same terms and votes,
  and a checkpoint of version 9 was refused.

There are no committed tests for the Promise wrappers in `cmd/wasm` or for the
new methods in `web/src/sim/source.ts`. The full check on the final commit is in
the pull request.

## Questions
