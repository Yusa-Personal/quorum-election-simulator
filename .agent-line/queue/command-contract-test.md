---
id: command-contract-test
status: ready
created: 2026-12-29T16:02:00+08:00
dependsOn: [protocol-select, architecture-protocols]
merge: runner
---
## Goal

The page sends commands to the simulation in two ways, and each has a Go and a
TypeScript side that only a review compares (`docs/architecture.md`, "Rules and
what enforces them"):

- `quorumSim` in `cmd/wasm/main.go` and `QuorumSimApi` in
  `web/src/sim/source.ts`;
- the routes in `internal/web/server.go` and `ServerSource` in the same
  TypeScript file.

A name changed in `source.ts`, or a `quorumSim` key changed in Go, compiles and
passes CI, and the button then does nothing. Add a test that fails instead.

Scope: a new Go test that reads the source files, as
`internal/core/event_contract_test.go` does: Go files through `go/parser`, which
also reads `cmd/wasm/main.go` in spite of its build tag, and TypeScript through
regular expressions that fail when they match nothing. It goes in
`internal/web`.

## Acceptance criteria

1. The keys of the `api` map in `cmd/wasm/main.go` equal the methods of
   `QuorumSimApi`.
2. The options that `start` reads with `opts.Get` equal the fields of
   `SourceOptions`.
3. The `POST /api/...` routes in `NewServer` equal the paths that `ServerSource`
   posts to, and its `EventSource` path is a `GET` route. The only `/api/`
   route the page does not use, `GET /api/config`, is listed in the test as an exception.
4. For each `POST` route, the JSON fields that the handler decodes equal the
   fields that `ServerSource` sends. A route without a body has none on either
   side.
5. A failure names the command or route, the side that lacks it and both files.
   Source text that the test cannot read, such as a renamed map or class, is a
   failure and not a pass.
6. The pull request shows the output for four temporary breaks, each reverted: a
   renamed `quorumSim` key, a removed route, a renamed JSON field in a handler,
   and a renamed option in `SourceOptions`.
7. In `docs/architecture.md`, the row of this rule names the new test instead of
   "Review only", and the sentence below the table about what CI runs stays
   true. Nothing else in that file changes.
8. No code outside the test changes. The full check of `docs/night-runner.md`
   section 4.1 passes.

## Out of scope

- Changing a command, a route or a status code. A mismatch that exists on `main`
  is reported in the pull request body, with `result: blocked` if the test cannot
  pass because of it.
- Argument types and order of the `quorumSim` functions.
- Code generation, and a check of the values in `GET /api/config`.
