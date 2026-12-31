---
item: protocol-persist-raft
result: blocked
---
## Summary

No code was written. The item requires a change to an existing golden file that
the full check does not allow on this branch, because the item does not give the
file's full path (`docs/night-runner.md` section 4.2).

## Tests run

- `scripts/existing-tests.test.mjs` with a temporary change to
  `internal/engine/testdata/raft_3_members.golden`, since restored: it fails and
  names that file.
- The full check of `docs/night-runner.md` section 4.1, on this report's commit.

## Questions

1. May this work change `internal/engine/testdata/raft_3_members.golden`? The item
   requires it (Scope and acceptance criterion 4), but names it only as
   `testdata/raft_3_members.golden`. `scripts/existing-tests.test.mjs` accepts a
   change to an existing test file only when the item gives its full path above
   `## Out of scope`, so the full check fails on any commit that updates it.
   Leaving it unchanged fails `TestGoldenTrace`, because Raft then writes
   `persisted` records. If yes, the item needs the full path.
2. Should Raft's new unit tests go into `internal/core/raft/node_test.go`? The item
   names it only as `node_test.go`, so the same check refuses a change to it. The
   item needs its full path, or a new test file such as
   `internal/core/raft/persist_test.go`, which needs no name.
3. How should the work be taken up again? This item stays claimed by its branch and
   pull request, and `raft-persisted-revive` depends on it. Either correct the
   paths in the queue file on `main` and have an interactive session do the work
   on this branch, which keeps the dependency as it is, or add the corrected work
   as an item with a new id and change `dependsOn` in `raft-persisted-revive`.
