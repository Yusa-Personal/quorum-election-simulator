---
id: architecture-protocols
status: ready
created: 2026-12-24T00:13:00+08:00
dependsOn: [protocol-select, web-protocol-scene, architecture-i18n]
merge: runner
---
## Goal

Plan step P0-9 of the multi-protocol work, tracked as issue #100 under
issue #90. This file is the whole scope; the issues are background.

`docs/architecture.md` already says that `raft` imports only
`internal/protocol`. It still names `raft.Output` as the seam between node and
runtime, has no registry and no `web/src/protocols/`, and offers only "A Raft
rule" under "Where to add things". Bring it up to date with the protocol seams
that `protocol-named-timers` to `protocol-select`, `web-protocol-view` and
`web-protocol-scene` added. Docs only.

The run reads the merged code, not those items: the items describe intent, the
code on `main` is the source of every statement. What is not on `main` is not
described as existing.

Scope:

- `docs/architecture.md`:
  - the package diagram and package list in "Go packages";
  - the diagram and folder list in "Front end (`web/src`)";
  - the "Seams" table;
  - the "Rules and what enforces them" table;
  - "Where to add things";
  - any other sentence that the merged protocol work made false, for example
    that `Member.handle` calls a `raft.Node` method.
- `readme.md`: the `--protocol` flag, nothing else.

## Acceptance criteria

1. The package diagram matches the imports that `go list` reports (`cmd/wasm`
   with `GOOS=js GOARCH=wasm`), including `internal/protocol`,
   `internal/protocol/registry` and every other package on `main`, such as
   `internal/core/bully` if it has landed. The pull request shows the
   `go list` output.
2. The front-end diagram's edges equal `ALLOWED` in
   `scripts/web-import-direction.test.mjs` exactly, and the folder list says
   what `protocols/` holds.
3. The "Seams" table lists `protocol.Node`, `TimerSpec`, `Scenario`, the
   registry and `web/src/protocols/`, each with its file and what it separates.
   The `raft.Output` row says what that type is for in the merged code, or
   goes. Every file path in the table exists; the `core.Timer` row names
   `internal/core/test_util.go`, which is now `test_util_test.go`.
4. The rules table states that domain packages import, of this repository's
   packages, only `internal/protocol`. The ban on `time`, `math/rand`, `sync`
   and logging that it states for `raft` stays. It also states that
   `web/src/protocols/` imports only `sim/` and `i18n/` and that only the entry
   files import it, enforced by `scripts/web-import-direction.test.mjs`. Rules
   that only a review enforces say so.
5. "Where to add things" has an entry for adding a protocol: the Go domain
   package, the registry, the TypeScript view, both dictionaries, and what the
   contract test (`internal/core/event_contract_test.go`) requires as merged.
   "A Raft rule" matches the merged code.
6. `readme.md` describes `--protocol` for `serve` and `play`, with its default
   and the values the registry accepts, and says that v0.4.0 does not have it.
   It does not say that the live site takes a `?protocol=` parameter unless
   `web/src/main.ts` reads one.
7. Every statement added or changed is checked against the merged code. The
   pull request lists each changed section, and any other `readme.md` sentence
   that the protocol work made inaccurate, without changing it.
8. Only `docs/architecture.md` and `readme.md` change, apart from this item's
   report. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- `docs/decisions.md`, `docs/night-runner.md` and any `docs/**/*-spec.md`,
  `*-plan.md` or `*-requirements.md`.
- Code changes of any kind, including fixing a mismatch found between an item
  and the merged code (report it in the pull request body).
- Describing planned work: Bully as a selectable protocol, `?protocol=`, or a
  contract test per protocol, unless it is on `main`.
- The i18n structure, which `architecture-i18n` described.
