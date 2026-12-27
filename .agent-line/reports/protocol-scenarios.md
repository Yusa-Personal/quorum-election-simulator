---
item: protocol-scenarios
result: done
---
## Summary

The split-vote rules moved from core into the Raft protocol. Core keeps the
locking and fires the timers a scenario picks.

- `internal/protocol/node.go`: `Scenario`, `Firing` and `Protocol.Scenarios`.
- `internal/core/raft/protocol.go`: the `"split-vote"` scenario, with the
  eligibility rules, pair choice and log text that were in core.
- `internal/core/quorum.go`: `RunScenario(name)` locks every member in
  ascending ID order, passes the statuses of the members that are alive and
  have started, logs the scenario's line at Info and applies its firings in
  order. `SplitVote()` calls it with `"split-vote"`.

A firing must name a member the scenario received. That is documented on
`Firing` and not checked at run time.

## Tests run

- New `internal/core/scenario_test.go`: a protocol without scenarios, an
  unknown name, which members a scenario sees, the order of firings, and the
  text and level of the split-vote log line.
- New `TestSplitVoteScenario` in `internal/core/raft/protocol_test.go`: the
  eligibility rules and the pair choice.
- `internal/core/splitvote_test.go` and the tests in `internal/web` and
  `internal/sim` are unmodified and pass under `-race`.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
