---
id: bully-domain
status: ready
created: 2026-12-22T11:46:00+08:00
dependsOn: [protocol-node-interface]
merge: runner
---
## Goal

Plan step P1-1 of the multi-protocol work, tracked as issue #102 under
issue #90. This file is the whole scope; the issues are background.

Bully election is the second protocol (decision D1 of issue #90). It is crash-stop and has no quorum; the highest live ID wins. It reuses the election-shaped events.

Scope:

New `internal/core/bully/` (node, protocol, tests), importing only `internal/protocol`.
- **Messages:** `election` (to higher IDs), `answer`, `coordinator` (to all), `heartbeat` (coordinator to all, periodic).
- **Timers:**
  - `leader-timeout`: random 1500–3000 ms, `Countdown`, reset by a heartbeat or coordinator message;
  - `answer-wait`: fixed (`MinMs == MaxMs`), 800 ms, which is more than the visualizer's maximum round trip of 2×260 ms (internal/sim/session.go:28-29);
  - `coordinator-wait`: fixed, 1500 ms;
  - `heartbeat`: fixed, 500 ms, periodic, coordinator only.
  - The durations are constants of the package.
- **Roles:** Follower, Candidate (electing), Leader (coordinator), reusing today's role strings. Display names come from the view.
- **Events:** `Notify` uses only `election_started`, `became_leader` and `became_follower`.
- **Status:** `Term` is 0 and `Halted` is never true. `LeaderID` is -1 until a coordinator is known, as in Raft.
- **Start:** arms `leader-timeout`.
- **A coordinator and `election`:** a coordinator that receives `election` from a lower ID replies `answer` and sends `coordinator` to the sender. It does not start an election.

Line numbers refer to `main` at `d1d4f79`. Earlier items of this chain move them;
the named files and symbols are the reference.

## Acceptance criteria

1. `go list -deps ./internal/core/bully` shows no repository package other than `internal/protocol`.
2. Tests without goroutines or sleeps cover:
   - with all alive, the highest ID becomes coordinator;
   - an `election` from a lower ID gets an `answer` and starts the receiver's own election if it is not already electing (a coordinator re-announces itself to the sender instead);
   - an `answer` cancels `answer-wait` and arms `coordinator-wait`;
   - `answer-wait` expiring makes the node coordinator and broadcasts `coordinator`;
   - `coordinator-wait` expiring restarts the election;
   - a `coordinator` from a higher ID makes the node a follower with that leader;
   - a `coordinator` from a lower ID makes a higher node start an election;
   - a heartbeat resets `leader-timeout`;
   - a coordinator ignores `leader-timeout`;
   - a 1-member cluster becomes coordinator on its first timeout.
3. `DescribeMessage` returns a distinct kind for each of the four message types.
4. No output is `Halt`, and no `Notify` uses an event type outside the three listed.
5. The `answer-wait` and `coordinator-wait` values and their reasoning are written in the package doc.
6. Not registered and no runtime change.
7. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Registration, the front end, revive, ring election.
