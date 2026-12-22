---
item: protocol-node-interface
result: done
---
## Summary

Added `internal/protocol/node.go` with the neutral `Node` interface, `Status`,
the outputs `Send`, `SetTimer`, `CancelTimer`, `Halt` and `Notify`, `Level`
(`Info`, `Warn`, `Error`), `TimerSpec`, `MessageInfo` and `Protocol`. The
timer rules are in the package doc in `internal/protocol/message.go`. The
package imports nothing.

Added `internal/core/raft/protocol.go`. `raft.Protocol()` (name `raft`) has
the `election`, `heartbeat` and `quorum-check` timers and adapts `raft.Node`
without changing it. It translates the legacy outputs in the order the item
lists. Notifications become `Notify` with the log text and level of
`internal/core/member.go`, and `Halted` becomes `Notify` followed by `Halt`.
`DescribeMessage` mirrors `messageEvent`.

No runtime file changed. `raft.Node`, `node_test.go`, `Member`, `sim`, `web`
and `cmd` are untouched.

## Tests run

- New `internal/core/raft/protocol_test.go`: the timer specs; `Start`;
  `Status` and its comparability; a table test of every legacy output's
  translation (outputs, order, log text, level); `OnTimer` dispatch compared
  with the legacy methods, plus nil for an unknown name; `OnMessage`;
  `DescribeMessage`.
- New `internal/core/raft_protocol_test.go`: `DescribeMessage` compared with
  `messageEvent` on all four payload types. It also drives a legacy node and
  the adapter through the same events and compares each `Notify` with the
  event `Member.apply` emits (type string and every field), covering all six
  notifying outputs.
- The full check of `docs/night-runner.md` section 4.1 (see the pull request
  body).

## Questions
