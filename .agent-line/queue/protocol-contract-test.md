---
id: protocol-contract-test
status: ready
created: 2026-12-28T16:00:00+08:00
dependsOn: [protocol-select, web-protocol-scene, protocol-drop-leader-notify]
merge: runner
---
## Goal

Plan step P1-2 of the multi-protocol work, tracked as issue #103 under
issue #90. This file is the whole scope; the issues are background.

`internal/core/event_contract_test.go` compares one global set of message kinds
and roles, taken from `internal/core/observer.go` and `raft.Role`, with the
unions in `web/src/sim/events.ts`. A second protocol needs its own set on both
sides. This step makes each protocol declare its sets and checks them per
protocol. Raft is still the only protocol in the registry, and nothing visible
changes. This step waits for `protocol-drop-leader-notify` because both edit
`internal/core/observer_test.go`.

Scope:

- `internal/protocol/node.go`: `Protocol` gets `Roles`, `MessageKinds` and
  `Events`, each a list of strings: the values of `Status.Role`, of
  `MessageInfo.Kind` and of `Notify.Event` that the protocol can produce.
- `internal/core/raft/protocol.go`: declare the three lists. Export the message
  kind constants (`KindRequestVote` and so on), as `internal/core/bully` does.
- `internal/core/observer.go`: remove the four `Message*` constants.
- `internal/core/event_contract_test.go`: replace the global checks of message
  kinds and roles with checks per registry protocol.
- `web/src/protocols/raft.ts`: `export const ROLES` and
  `export const MESSAGE_KINDS`.
- `web/src/sim/events.ts`: `MessageKind` and `Role` become `string`.
  Front-end code that relied on the unions gets the smallest change that
  compiles; `raft.pose` gives the follower pose for a role it does not know.

## Acceptance criteria

1. For each name in the registry, the contract test reads
   `web/src/protocols/<name>.ts` and compares `ROLES` and `MESSAGE_KINDS` with
   the Go lists as sets. It fails when the file or either list is missing, and
   a failure names the protocol, the list and the differing values.
2. The pull request shows the test's output for three temporary breaks, each
   reverted: a kind missing in TypeScript, a role missing in Go, and a renamed
   list in `raft.ts`.
3. A Go test checks, for each registry protocol, that the kinds
   `DescribeMessage` returns for one sample of each of its message types are
   exactly its `MessageKinds`. Another checks that Raft's `Roles` are exactly the
   `String()` values of `raft.Role`, as `TestEventContractRoles` reads them today.
4. A Go test drives nodes of each registry protocol and collects the
   `Notify.Event` values. They are exactly the protocol's `Events`, and each is
   the value of an `EventType` constant.
5. The tests of criteria 3 and 4 fail for a registry protocol for which they
   have no samples, so that a new protocol cannot pass unchecked.
6. The checks of the event fields and of `EventType` are unchanged.
7. No other test changes, except that `internal/core/raft_protocol_test.go`,
   `internal/core/observer_test.go`, `internal/core/member_run_test.go` and
   `internal/sim/session_test.go` name the Raft kinds by the constants of the
   `raft` package instead of the removed ones. Their assertions stay the same.
8. `internal/core/raft` still imports only `internal/protocol` of this
   repository's packages.
9. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Registering Bully or declaring its lists (`bully-runtime`).
- Code generation, JSON Schema and a versioned event envelope.
- Any change to the events on the wire or to what the page shows.
- `docs/architecture.md`; `docs-bully` updates it.
