---
item: command-contract-test
result: done
---
## Summary

`internal/web/command_contract_test.go` compares both sides of each command the
page sends. It reads the source files, Go through `go/parser` and TypeScript
through regular expressions.

- `TestCommandContractWasm`: the keys of the `api` map in `cmd/wasm/main.go` and
  the methods of `QuorumSimApi`.
- `TestCommandContractStartOptions`: the options that `start` reads with
  `opts.Get` and the fields of `SourceOptions`.
- `TestCommandContractRoutes`: the `/api/` routes of `NewServer` and the paths
  that `ServerSource` requests, and for each `POST` route the JSON fields that
  the handler decodes and those that `ServerSource` sends. `GET /api/config` is
  the one listed exception.

Source text that the test cannot read fails it. Both sides agree on `main`, so
no other code changed. In `docs/architecture.md`, the row of this rule names the
new test.

## Tests run

- The four temporary breaks of criterion 6, and further ones such as a renamed
  map, class and interface. The contract test failed for each (output in the
  pull request body). They were made in a copy of the sources outside the
  checkout.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
