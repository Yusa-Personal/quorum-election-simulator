---
item: core-delete-load-test
result: done
---
## Summary

Deleted `internal/core/load_test.go`. Its only live line was `package core`;
every other line was a comment or blank, and it had no build constraint. No
Go code, workflow or document refers to the file, so nothing else changes.

## Tests run

- `go test ./internal/core/` passes after the deletion.
- The full check of `docs/night-runner.md` section 4.1 runs on the tip that
  holds this report; its results are in the pull request body.

## Questions
