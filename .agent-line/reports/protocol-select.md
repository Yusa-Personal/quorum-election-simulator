---
item: protocol-select
result: done
---
## Summary

A protocol can be chosen by name. Raft is the default and the only entry.

- `internal/protocol/registry`: `Lookup`, `Names` and `Default`.
- `play` and `serve` take `--protocol`; an unknown name is an error that lists
  the valid names, returned before a cluster starts.
- `sim.Config.Protocol` and the WebAssembly option `protocol` choose it for a
  session. An unknown name runs the default; the WebAssembly build first logs
  one console warning.
- `quorum_started`, live and in the snapshot, carries `protocol`.
  `/api/config` adds `protocol` and `protocols`.
- `web/src/sim/events.ts` and `web/src/sim/source.ts` declare the new fields.

`Quorum.Start` sets the event field only when `Options.Protocol` was given.
`TestRaftRunEvents` pins the fields of `quorum_started` for a quorum created
without a protocol, and the item keeps existing tests unmodified. `sim.Session`
and `play` always give one, so every viewer sees the name.

## Tests run

- New tests: the registry, the unknown-name error of both commands, the event
  field in `internal/core`, `internal/sim` and over the event stream of
  `internal/web`, and the new `/api/config` fields.
- `play --protocol nosuch` and `serve --protocol nosuch` run from a built
  binary: exit code 1, with the valid names listed.
- The built WebAssembly module run in headless Chromium: without a protocol and
  with `raft` it logs nothing; with `nosuch` it logs one warning. Raft elects a
  leader in each case.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
