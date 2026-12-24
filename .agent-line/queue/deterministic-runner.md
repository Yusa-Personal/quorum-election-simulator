---
id: deterministic-runner
status: ready
created: 2026-12-25T01:30:00+08:00
dependsOn: []
merge: runner
---
## Goal

The deterministic runner of step L5 of the multi-protocol work, tracked in
issue #90, brought forward from after Phase 1. This file is the whole scope;
the issue is background. The rest of L5 (a conformance suite) stays later.

A run of the simulator cannot be repeated today. `internal/core` runs one
goroutine per member, `internal/sim` ties its clock to wall time, and timeouts
and latencies come from the global `math/rand`. This item adds a
single-threaded runner that drives `protocol.Node` from an event queue in
virtual time, so that the same input always gives the same trace, and uses it
to check over many seeds that no term has two leaders.

Scope: a new package `internal/engine` and its tests.

- **Input:** a `*protocol.Protocol`, the member count (IDs `0` to `n-1`), a
  seed, the one-way message latency range `[min, max)` in milliseconds, the
  virtual time at which the run ends, and a list of stops, each a time and a
  member ID. A stop is a crash: the member does not come back.
- **Output:** the trace, a list of records in the order they happened. Each
  holds its virtual time and the member it concerns. It covers every message
  sent, timer set (with the drawn duration), timer cancelled, `Notify`, change
  of `Status`, and member stopped. It has one byte encoding, which the tests
  compare.
- **Time and randomness:** time is a whole number of milliseconds. All random
  values of a run come from one `math/rand/v2` PCG source made from the seed.
- **Order:** events run by time, then in the order they were queued. Stops are
  queued before the members start, and members start in ascending ID order. No
  result may depend on map iteration order.
- **Timers:** the rules in the package comment of `internal/protocol/node.go`.
  A periodic timer is armed again before its `OnTimer` call, so that a cancel
  or a new set in that call wins.
- **Stopped members:** a member stops at a stop from the input or at a `Halt`
  output. Messages it sent earlier are still delivered; messages and timers
  addressed to it are dropped.

If `architecture-protocols` has merged before this item, add the package to
the package diagram and list of `docs/architecture.md`. Otherwise leave that
file alone: `architecture-protocols` draws every package on `main`.

## Acceptance criteria

1. The non-test files of `internal/engine` import no package of this repository other than `internal/protocol`. They start no goroutine and use neither the wall clock nor the global functions of `math/rand` or `math/rand/v2`.
2. Two runs with the same input give byte-identical encoded traces, and two different seeds named in the test give different ones (test, with Raft and a stop).
3. A test compares the trace of one fixed input with a golden trace committed under `internal/engine/testdata/`. It passes natively and as WebAssembly: `GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./internal/engine`. CI does not run the second command, so the pull request states its result.
4. Tests with a stub protocol show that a cancelled or replaced timer never reaches the node, that a periodic timer repeats until cancelled, also when it is cancelled in its own `OnTimer` call, that a random duration lies in `[MinMs, MaxMs)`, and that a fixed one is exact and draws no random value.
5. Tests with a stub protocol show that events due at the same time run in the order they were queued, and that a stopped or halted member handles no further event.
6. A safety test runs Raft with 3, 5 and 7 members over 1,000 seeds each. For each seed it runs once to find the first leader, then again with the same seed and a stop of that leader after its election. No term has two leaders in any run. A failure prints the member count, the seed and the stop, which are enough to repeat the run. The test also fails if no run elects another leader after the stop, so that it cannot pass on runs where nothing happens.
7. The check that the safety test uses reports a violation for a deliberately broken stub protocol whose members vote more than once in a term.
8. All existing tests pass unmodified, and the full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Network faults (loss, duplication, partitions) and reviving a member.
- Any command, HTTP route, WASM function, page change or replay link.
- Replacing `Member`, `Quorum` or `sim.Session`, or comparing them with the runner.
- Changing `internal/protocol`, `internal/core`, `internal/sim` or a protocol's rules.
- Changing `.github/`.
