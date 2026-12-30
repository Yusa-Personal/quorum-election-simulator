---
item: member-revive
result: done
---
## Summary

A stopped member can start again with fresh state under Bully. Raft refuses it.
Nothing on the page sends the command yet.

- `protocol.Protocol.FreshRevive`: true for Bully, false for Raft.
- `Quorum.ReviveMember(id)` puts a new member with a new node on the stopped
  one's inbox and publishes the new event `revived`.
  - It first waits until the stopped member's goroutine has returned, so no event
    of the old member can follow, and then empties the inbox.
  - It adds to `internalWg` while it holds the lock of a live member. That member
    cannot halt meanwhile, so the count is never zero at that moment. Without a
    live member the revive is refused.
- `Size` and `quorum_ended` read a fixed number instead of the member map.
- `Session.Revive`, `POST /api/revive`, `quorumSim.revive` and, in
  `web/src/sim/`, the event type and `revive(id)` in both sources.

## Tests run

- New `internal/core/revive_test.go`: Bully takeover and a lower member's return,
  each refusal, event order after a kill and after a halt, the discarded inbox,
  the end of the quorum, and two concurrent runs, one of them with a stand-in
  protocol whose members halt by themselves.
- New tests in `internal/sim/session_test.go` and `internal/web/server_test.go`.
  Existing tests are unchanged.
- The new tests under `-race -count=10`: pass.
- In scratch copies, each of these changes made at least one new test fail: no
  emptying of the inbox, no wait for the old goroutine, an `Add` after a plain
  check for a live member, and `Size` reading the map.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
