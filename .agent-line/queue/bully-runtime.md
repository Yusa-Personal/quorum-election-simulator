---
id: bully-runtime
status: ready
created: 2026-12-28T16:01:00+08:00
dependsOn: [bully-domain, protocol-contract-test]
merge: runner
---
## Goal

Plan step P1-3 of the multi-protocol work, tracked as issue #104 under
issue #90. This file is the whole scope; the issues are background.

`internal/core/bully` implements Bully as a `protocol.Node`, but the registry
does not return it. Make it selectable and prove it on the real runtime, clock
and session. Raft stays the default and does not change.

Scope:

- `internal/protocol/registry/registry.go`: add `bully`.
- `internal/core/bully/bully.go`: declare `Roles`, `MessageKinds` and `Events`,
  which `protocol-contract-test` added to `Protocol`. `doc.go`: remove the
  statement that the package is not registered with the runtime.
- `internal/core/member.go`: the start line `Member N: Started Raft Node` is
  wrong for Bully. Raft's line stays exactly as it is, because
  `member_run_test.go` asserts it; Bully's is `Member N: Started Bully Node`.
- `web/src/protocols/bully.ts`: only `ROLES` and `MESSAGE_KINDS`, which the
  contract test requires. It is not a view and `index.ts` does not import it.
- Tests: a new `internal/core/bully_runtime_test.go` in package `core`, so that
  it can use `MockTimer`; a session test in `internal/sim`; and the Bully
  samples that the contract tests need.

## Acceptance criteria

1. `play --protocol bully` and `serve --protocol bully` start a Bully cluster.
   With `serve`, `quorum_started` carries `"protocol":"bully"`. The pull request
   shows the log lines of a `play` run with a coordinator elected, and the first
   events of `GET /api/events`.
2. On `MockTimer`, in a five-member Bully quorum, member 4 becomes leader and
   every other live member's status names it as leader.
3. In the same quorum, after member 4 is killed, member 3 becomes leader; after
   member 3 is killed, member 2 does.
4. After every member but member 0 is killed, member 0 becomes leader. No
   `halted` event is emitted, and the quorum does not end until member 0 is
   killed too.
5. With `sim.Session` running Bully, an `election_started` opens the slow
   window: the next `clock` event has the slowed factor.
6. `SplitVote` on a Bully quorum returns false and changes nothing.
7. The contract tests of `protocol-contract-test` pass for `bully`, and fail
   when `web/src/protocols/bully.ts` is removed (checked once, not committed).
8. All Raft tests pass unmodified, and no Raft event or log line changes.
9. `go test -race -count=3 ./internal/core ./internal/sim` passes (a flakiness
   guard).
10. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Bully's rules and timer values. If a test shows that a rule is wrong on the
  runtime, report `blocked` with the evidence instead of changing the rule.
- Reading `?protocol=` or choosing a view (`web-protocol-select`), and Bully's
  text and packets (`web-bully-view`). Until then the page shows a Bully
  cluster in the Raft view.
- Reviving a member (issue #107).
- `readme.md` and `docs/architecture.md`; `docs-bully` updates them.
