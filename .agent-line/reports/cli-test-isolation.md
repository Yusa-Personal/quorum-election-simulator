---
item: cli-test-isolation
result: done
---
## Summary

The tests of `internal/cobra` pass alone, in any order and repeated. Only
`internal/cobra/cobra_test.go` changes.

- `testRoot`, a `sync.OnceValue(InitCLI)`, builds the command once per process,
  and both tests take it from there.
- `TestUnknownProtocol` resets the output, the arguments and the `protocol`
  flag of the shared command when it ends.
- The assertions of both tests are the same.

## Tests run

- On the base commit, `go test -run TestProtocolFlagDefault ./internal/cobra`
  failed and `go test -count=2 ./internal/cobra` panicked with
  `flag redefined: members`.
- Each test passed when `-run` selected it alone.
- `go test -race -count=3 -shuffle=<seed> ./internal/cobra` passed with the
  seeds 1 to 5, a fixed seed in place of `on` so that a run can be repeated.
- The outputs are in the pull request body.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
