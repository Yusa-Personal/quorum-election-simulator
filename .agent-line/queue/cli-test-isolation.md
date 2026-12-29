---
id: cli-test-isolation
status: ready
created: 2026-12-29T16:00:00+08:00
dependsOn: [protocol-select]
merge: runner
---
## Goal

The tests in `internal/cobra/cobra_test.go` depend on each other. `InitCLI`
registers the flags on the package's `rootCmd`, and only `TestUnknownProtocol`
calls it:

- `TestProtocolFlagDefault` fails when it runs alone or first, because the
  `protocol` flag is not registered yet;
- `go test -count=2` panics with `flag redefined: members`, because `InitCLI`
  runs twice in one process.

Codex reported this on pull request #143. The program itself calls `InitCLI`
once and is not affected. Make each test pass alone, in any order and repeated.

Scope: `internal/cobra/cobra_test.go` only. The tests share one command that
`InitCLI` built once, for example through `sync.OnceValue`.

## Acceptance criteria

1. Each test of the package passes when `-run` selects it alone.
2. `go test -race -count=3 -shuffle=on ./internal/cobra` passes with five
   different shuffle seeds. The pull request shows the seeds.
3. The pull request shows both failures above on the base commit.
4. No test that calls `Execute` leaves state that another test reads.
5. The assertions of both tests stay the same.
6. Only `internal/cobra/cobra_test.go` changes, apart from this item's report.
   The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Changing `InitCLI`, a command, a flag or an error message.
- New tests of `play` or `serve`.
