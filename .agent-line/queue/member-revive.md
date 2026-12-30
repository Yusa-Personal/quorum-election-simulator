---
id: member-revive
status: ready
created: 2026-12-30T12:00:00+08:00
dependsOn: [bully-runtime, command-contract-test]
merge: owner
---
## Goal

Plan step P1-6 of the multi-protocol work, the Go half, tracked as issue #107
under issue #90. This file is the whole scope; the issues are background.

Stopping a member is final today. Bully's defining moment, the highest ID coming
back and taking over, needs a member that can return. Let a stopped member start
again with fresh state where the protocol allows it. Raft does not allow it: a
member that forgot its vote could vote twice in one term.

`web-member-revive` adds the click on the page. After this item the page can send
the command, but nothing on it does.

Scope:

- `internal/protocol/node.go`: `Protocol.FreshRevive bool`, true for Bully and
  false for Raft.
- `internal/core`: `Quorum.ReviveMember(id int) bool`, and the event type
  `revived`, which carries only the member's ID.
- `internal/sim/session.go`: `Session.Revive(id int)`, like `Kill`.
- `internal/web/server.go`: `POST /api/revive` with `{"id": <member id>}`, which
  answers as `/api/kill` does.
- `cmd/wasm/main.go`: `quorumSim.revive(id)`, on a goroutine as `kill` is.
- `web/src/sim/events.ts` and `web/src/sim/source.ts`: the event type, and
  `revive(id)` in `SimSource`, `QuorumSimApi` and both sources. The contract tests
  need them.

Findings from a prototype, for the implementation:

- `ReviveMember` puts a new `Member` with a new node in the stopped one's place, on
  the same inbox, because the networker's map of inboxes is read without a lock.
- The inbox of a stopped member fills with messages that nobody reads: 45 after 20
  simulated seconds in a cluster of five. The new member must not receive them. A
  message still in flight when the member returns may arrive.
- The stopped member's goroutine may still be running and reading that inbox. Wait
  until it has returned before the inbox is emptied and the new member starts.
  That goroutine takes the member's `mu` and never `q.mu`.
- `Start` waits on `internalWg`, so an `Add` must not follow the moment the count
  reaches zero. A live member can halt by itself under its own `mu` without
  `q.mu`; reading `IsAlive` and then calling `Add` is not enough.
- `Size` and the `quorum_ended` event read `len(q.members)` without `q.mu`. That is
  a data race once an entry of the map is replaced; the race detector reports it.
- The session publishes its quorum before `q.Start()`, so a revive can arrive
  before the members run.
- Bully's node needs no change: the highest member starts an election when it hears
  a lower coordinator's heartbeat.

## Acceptance criteria

1. In a five-member Bully quorum on `MockTimer`, after member 4 is stopped and
   member 3 leads, reviving 4 returns true, 4 becomes leader again and every other
   member follows it. Reviving a stopped member whose ID is lower than
   the leader's leaves that leader in place.
2. `ReviveMember` returns false and changes nothing, with no event, when the
   protocol has `FreshRevive` false, the ID is unknown, the member is alive, no
   member is alive, `Start` has not run, or the quorum has ended or been stopped.
   Each case has a test.
3. A revive publishes one `revived` event, after the member's `stopped` and before
   the new member's first `status`. No event of the old member follows `revived`.
4. The revived member handles no message that reached its inbox while it was
   stopped. A test fails when the inbox is not emptied.
5. After a revive the quorum ends only when every member, the revived one included,
   has stopped, and `quorum_ended` is published once.
6. A test runs revive, kill, `Snapshot` and `Size` from several goroutines, started
   before `Start` and followed by `Stop`, and passes under `-race` without a
   deadlock. A second test does so with a stand-in protocol that allows a revive
   and whose members halt by themselves.
7. A session test revives a member under Bully, also while the clock is paused, and
   shows that `Revive` does nothing under Raft and before `Start`. A server test
   covers the route and its refusal of a bad body.
8. Every existing test passes unmodified, the contract tests included, apart from
   additions. Raft's behaviour and its events do not change.
9. The full check of `docs/night-runner.md` section 4.1 passes. The pull request
   shows the result of the new tests under `-race -count=10`.

## Out of scope

- Reviving a Raft member, and persisted state.
- Anything visible on the page: the click, texts, the feed line.
- A `revive` command for `play`.
- A change to Bully's rules or to the deterministic runner in `internal/engine`.
- `readme.md` and `docs/architecture.md`; `web-member-revive` updates them.
