---
item: protocol-contract-test
result: done
---
## Summary

Each protocol declares its roles, message kinds and events, and the contract
test checks them for every protocol in the registry.

- `protocol.Protocol` has `Roles`, `MessageKinds` and `Events`. Raft declares
  all three and exports its kind constants. The `Message*` constants of
  `internal/core/observer.go` are gone.
- `internal/core/event_contract_test.go` compares `Roles` and `MessageKinds`
  with `ROLES` and `MESSAGE_KINDS` in `web/src/protocols/<name>.ts`, the kinds
  `DescribeMessage` returns with `MessageKinds`, and the events the nodes report
  with `Events` and the `EventType` constants. A registry protocol without
  samples fails. The checks of the event fields and of `EventType` are
  unchanged.
- `MessageKind` and `Role` in `web/src/sim/events.ts` are `string`. `raft.pose`
  gives the follower pose for an unknown role. No other front-end code had to
  change.

## Tests run

- Temporary breaks, each reverted: a kind missing in TypeScript, a role
  missing in Go, a renamed list in `raft.ts`, and Bully added to the registry.
  The contract test failed for each (output in the pull request body).
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
