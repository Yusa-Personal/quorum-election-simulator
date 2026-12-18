---
id: core-delete-load-test
status: ready
created: 2026-12-19T00:53:00+08:00
dependsOn: []
merge: runner
---
## Goal

`internal/core/load_test.go` holds no code. Its only live line is
`package core`; every other line is a comment or blank, and the commented
code uses `q.LeaderID` on a `Quorum` and a bare `Heartbeat` message type,
neither of which exists any more. The domain model refactor (pull request #4)
left the choice between rewriting the file and deleting it as a follow-up.
The owner decided on 2026-12-19 to delete it.

Delete `internal/core/load_test.go`.

## Acceptance criteria

- `internal/core/load_test.go` does not exist.
- The diff against the base holds that one deleted file and this item's
  report, and nothing else.
- The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Writing a load test to replace it.
- Any other file under `internal/core/`.
