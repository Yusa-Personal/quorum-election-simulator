---
item: protocol-named-timers
result: done
---
## Summary

`internal/core/member.go` now runs the member's timers from a table built from
`raft.Protocol().Timers`: one `ITimer` (one-shot) or `ITicker` (periodic) per
declared name. The three Raft timer fields, the two interval constants and
`electionTimeout` are gone. `Member` still holds `*raft.Node`, and the legacy
outputs are executed through the table's set and cancel operations.

- Run creates every timer stopped under `m.mu`, arms the one marked
  `Countdown` without naming it, sets `started`, and then emits `status` and
  `election_timer`, as before.
- The event loop reads the timer channels through four fixed `select` slots
  (`maxTimers`); an unused slot is a nil channel. `NewQuorumWithOptions`
  panics for a protocol that declares more timers. There are no forwarding
  goroutines and no `AfterFunc`.
- Durations: `MinMs` when `MaxMs == MinMs`, otherwise
  `MinMs + rand.Intn(MaxMs-MinMs)` ms.
- Stale fires (deliberate change): a fire reaches the node only while its
  timer is armed and its stamp is not earlier than the first fire the last set
  scheduled. Setting or cancelling a timer discards a value left in its
  channel.
- `SplitVote` checks `started` instead of `electionTimer == nil`.

## Tests run

- New: `TestFirstEventsAreStatusThenElectionTimer`,
  `TestReplacedOrCancelledTimerNeverReachesNode`,
  `TestPeriodicTimerFiresEveryIntervalFromSet`, `TestTimerDuration`,
  `TestTooManyTimersPanics` (`internal/core/member_timers_test.go`).
- Existing tests are unmodified, except the timer setup of the
  `memberNotifications` helper in `internal/core/raft_protocol_test.go`.
- `go test -race -count=3 ./internal/core ./internal/sim` passed.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
