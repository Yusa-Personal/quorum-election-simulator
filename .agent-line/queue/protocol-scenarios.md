---
id: protocol-scenarios
status: ready
created: 2026-12-22T11:44:00+08:00
dependsOn: [protocol-runtime-node]
merge: runner
---
## Goal

Plan step P0-5 of the multi-protocol work, tracked as issue #96 under
issue #90. This file is the whole scope; the issues are background.

`Quorum.SplitVote` encodes Raft rules: no leaders, below `MaxElectionFailures`, grouped by term, forced election timeouts (internal/core/quorum.go:258-312). This step moves the Raft logic into the protocol. Core keeps the generic part: the lock discipline (internal/core/quorum.go:262-276) and firing a timer under the lock.

Scope:

- `internal/protocol`: `Protocol.Scenarios map[string]Scenario`;
  - `Scenario func(statuses []Status, intn func(int) int) ([]Firing, string)`. The string is a log line: core logs it at Info before applying the firings, and logs nothing when there are no firings;
  - `Firing{Member int; Timer TimerName}`, where `Member` is the member ID (`Status.ID`).
- `internal/core/raft/protocol.go`: a `"split-vote"` scenario with the eligibility and pair choice of internal/core/quorum.go:278-307. It returns the log text of internal/core/quorum.go:308 unchanged.
- `internal/core/quorum.go`: `RunScenario(name) bool`. It passes only members that are alive and have started, and applies each firing with `handleLocked(OnTimer)`. `SplitVote()` becomes `RunScenario("split-vote")`.

Line numbers refer to `main` at `d1d4f79`. Earlier items of this chain move them;
the named files and symbols are the reference.

## Acceptance criteria

1. All 6 tests in `internal/core/splitvote_test.go` pass unmodified under `-race`.
2. `internal/web/server_test.go` `TestSplitVote` and all session tests pass unmodified.
3. `internal/core/quorum.go` has no reference to `raft` roles or `MaxElectionFailures`, comments included; the `SplitVote` doc comment is reworded.
4. With a stub protocol that has no scenarios, `RunScenario("split-vote")` returns false and emits no event (new test).
5. An unknown scenario name returns false (new test).
6. The ascending-ID lock order and its comment are kept.
7. The "Split vote: members … time out together at term …" log line keeps its text and level (test).
8. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Rename the HTTP route, the WASM function or `SimSource.splitVote`.
- Add new scenarios.
