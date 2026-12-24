---
item: bully-domain
result: done
---
## Summary

New package `internal/core/bully`: the Bully election algorithm as a
`protocol.Node`. It imports only `internal/protocol` and is not registered with
the runtime.

- Messages `Election`, `Answer`, `Coordinator` and `Heartbeat` carry no
  payload. `DescribeMessage` gives each its own kind: `election`, `answer`,
  `coordinator` and `heartbeat`.
- Timers: `leader-timeout` (1500–3000 ms, `Countdown`), `answer-wait` (800 ms),
  `coordinator-wait` (1500 ms) and `heartbeat` (500 ms, periodic). The
  durations are package constants, and the package doc gives the reasoning.
- Roles reuse Raft's strings. `Term` is 0, `Halted` is never true, and
  `LeaderID` is -1 until a coordinator is known and while electing.
- `Notify` uses only `election_started`, `became_leader` and
  `became_follower`. There is no `Halt`.
- `Start` arms `leader-timeout`. A coordinator that receives `election` from a
  lower ID replies `answer` and `coordinator` and does not start an election.

## Tests run

- `internal/core/bully/bully_test.go` covers every case of acceptance
  criterion 2, plus heartbeat sending, recovery after the coordinator dies,
  distinct message kinds and the protocol description. It uses no goroutines
  or sleeps.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
