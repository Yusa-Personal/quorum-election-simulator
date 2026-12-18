---
id: docs-split-vote-status
status: ready
created: 2026-12-18T22:27:00+08:00
dependsOn: []
merge: runner
---
## Goal

Three sentences still call the "two candidates at once" scenario planned. It
is implemented on `main`: pull request #47 merged it on 2026-11-19
(`POST /api/split-vote` in `internal/web/server.go`, `splitVote` in
`cmd/wasm/main.go`, the `split-vote` button in `web/src/ui/hud.ts`, report
`.agent-line/reports/sim-clock-pr4.md`). It is not in a release yet: the
latest release is v0.4.0, and `internal/config/config.go` says `0.4.0`.

Correct the three sentences so that each says what is true today:

1. `readme.md`, section "Status and limitations": the bullet that begins
   `**A "two candidates at once" scenario**` ends with `Still planned.`
   Replace those two words with the status the bullet above it already uses,
   ``Implemented on `main`, not yet released.`` Re-wrap the lines of that
   bullet if the last one becomes too long; change no other word of it.
2. `readme.md`, section "Further reading": the "Simulation clock design"
   entry ends with ``automatic slow motion during elections (on `main`, not
   yet released), and the planned two-candidate scenario.`` Change that ending
   to ``and automatic slow motion during elections and the two-candidate
   scenario (both on `main`, not yet released).`` Re-wrap the lines of that
   entry as needed; leave its link and the words before that ending as they
   are.
3. `docs/architecture.md`, section "Run modes": the sentence that says where
   the simulation clock is described ends with the clause `; its pull request
   4 is still planned.` The clause runs over a line break in the file. Remove
   it, semicolon included, and end the sentence with a full stop after the
   link.

## Acceptance criteria

- `grep -n -i "planned" readme.md docs/architecture.md` prints nothing. Today
  it prints exactly three lines: `readme.md:391`, `readme.md:417` and
  `docs/architecture.md:166`.
- The readme bullet says the scenario is implemented on `main` and not yet
  released, and the "Further reading" entry says the scenario is on `main`
  and not yet released.
- The diff touches only the lines of that bullet, of that entry and of that
  sentence. Apart from re-wrapping, no word outside the three changes above
  changes, and no link target changes. No other file changes except this
  item's report.
- The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- The readme's table of page controls, which has no row for the split-vote
  button, and the route and function lists under "Run modes" in
  `docs/architecture.md`, which omit `/api/split-vote` and `splitVote`.
- The version numbers, and the sentence that says the two parts ship in
  v0.5.0.
- Any other sentence of either file, and any other file.
