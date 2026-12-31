---
id: docs-bully
status: ready
created: 2026-12-28T16:04:00+08:00
dependsOn: [web-bully-view, docs-diagrams-protocols]
merge: runner
---
## Goal

Plan step P1-7 of the multi-protocol work, tracked as issue #108 under
issue #90. This file is the whole scope; the issues are background.

`readme.md` presents the simulator as Raft only. Once Bully can be chosen,
describe it and how to choose it, and correct what the Bully steps made false.
Docs only. The run reads the merged code, not the queue items: the code on
`main` is the source of every statement. This step waits for
`docs-diagrams-protocols` because both edit the same two files.

Scope:

- `readme.md`:
  - the introduction: two protocols, Raft the default;
  - `--protocol` for `serve` and `play` (check the text that
    `architecture-protocols` added) and `?protocol=` for the live site;
  - "Watch an election": what differs on the page with Bully;
  - a "Bully election" part beside "Election behavior", with its rules and a
    timer table; "Election behavior" says that it describes Raft;
  - "Current limitations";
  - any other sentence that is true for Raft only and does not say so.
- `docs/architecture.md`: the package diagram, "Seams", "Rules and what enforces
  them", "Where to add things", and every statement that Bully is not selectable
  or that the message kinds and roles are checked against
  `web/src/sim/events.ts`. The lists of commands under "Run modes" also lack the
  split vote (`POST /api/split-vote` and `quorumSim.splitVote`); add it.

## Acceptance criteria

1. `readme.md` documents `--protocol` and `?protocol=`: the accepted values, the
   default, what an unknown value does in each mode, that switching needs a
   restart of the server or a reload of the page. It says that a release
   has `?protocol=` or Bully only if that release's tag contains it. v0.5.0 has
   `--protocol`, with `raft` as the only value.
2. It states Bully's rules as implemented in `internal/core/bully`: who starts an
   election, who answers, who becomes coordinator, and what a lower member's
   claim causes. The timer values are those in the code, and the pull request
   names the constant behind each.
3. The limitations say that Bully has no quorum, so with a partition it could
   have two coordinators; that partitions are not simulated; and whether a
   stopped member can come back.
4. `docs/architecture.md` describes the contract test per protocol and what a new
   protocol must provide for it, and its package diagram matches what `go list`
   reports. The pull request shows the output.
5. Every statement added or changed is checked against the merged code. The pull
   request lists each changed section with the file that supports it.
6. Every changed mermaid block parses, checked with
   `npx -y @mermaid-js/mermaid-cli` if it is available. Otherwise the pull
   request says under `## Unresolved` that rendering was not verified.
7. Only `readme.md` and `docs/architecture.md` change, apart from this item's
   report. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Code changes. A mismatch found in the code goes in the pull request body.
- `docs/decisions.md`, `docs/night-runner.md` and any `docs/**/*-spec.md`,
  `*-plan.md` or `*-requirements.md`.
- Translating the documents, and `docs/visualizer-preview.png`.
- Describing planned work, such as reviving a member, unless it is on `main`.
