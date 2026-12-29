---
id: bully-engine-test
status: ready
created: 2026-12-29T16:01:00+08:00
dependsOn: [bully-domain, deterministic-runner]
merge: runner
---
## Goal

`internal/engine` runs a protocol on one thread in virtual time, so a seed
always gives the same trace. `raft_test.go` uses it to check Raft over 1000
seeds. Bully has only hand-written cases in `internal/core/bully`. Check Bully
the same way: whatever members crash and whenever, the live members end up
agreeing on the highest live ID.

Scope: a new `internal/engine/bully_test.go`, its golden file in
`internal/engine/testdata/`, and in `raft_test.go` only the move of the golden
comparison into a helper that both tests call. No code outside tests changes.
The new test uses `bully.Protocol()` directly and does not need Bully in the
registry. The latency range is that of `raftConfig`, 180 to 260 ms.

## Acceptance criteria

1. For clusters of 1, 3, 5 and 7 members and 1000 seeds each, a run with no
   crash ends with the highest ID as coordinator.
2. For the same sizes and seeds, a run crashes a random subset of the members,
   from none to all but one, at random times in the first 12 s. The choice comes
   from the seed alone. Some of the crashes fall during an election.
3. At the end of every run, each live member's status names the highest live ID
   as leader. That member has the role `Leader` and the others `Follower`. No
   member is halted, and every term is 0.
4. After the last crash, or the start if there is none, no live member's status
   changes later than 5000 ms. The run ends well after that, so that the check
   can fail. When the item was written, a trial of 1000 seeds per size
   measured at most 3995 ms.
5. A failure names the size, the seed and the crashes, so that it can be run
   again.
6. A test shows that the check can fail: a stand-in protocol in the test file, in
   which each member makes itself leader, is reported.
7. A golden trace of one three-member run with one crash is stored in
   `internal/engine/testdata/` and compared as `TestGoldenTrace` does. The
   comparison code is shared, not copied, and the Raft golden file is unchanged.
8. The new tests take less than 10 s without `-race`.
9. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Changing Bully's rules or timers, or the engine. If a seed breaks criterion 3
  or 4, report `blocked` with that seed and its trace instead.
- Lost messages, partitions and reviving a member.
- Bully on the real runtime (`bully-runtime`).
