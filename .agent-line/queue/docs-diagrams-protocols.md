---
id: docs-diagrams-protocols
status: ready
created: 2026-12-25T01:12:22+08:00
dependsOn: [architecture-protocols]
merge: runner
---
## Goal

Redraw the mermaid diagrams that the multi-protocol work makes inaccurate and
that `architecture-protocols` does not own. Docs only. This file is the whole
scope.

The run reads the merged code, not the queue items: the code on `main` is the
source of every name and arrow. What is not on `main` is not described as
existing.

Scope:

- `readme.md`, "Run modes and layers": the flowchart, which shows
  `internal/core/raft` as the only domain package under the runtime, and the
  component table under it (`raft.Node`, `raft.Cluster`, what `Member`
  executes). Both match the merged packages and seams: the protocol interface,
  the registry, and `internal/core/bully` if present. Bully is shown as
  selectable only if the registry on `main` returns it.
- `readme.md`, "From an event to its effects": the sequence diagram and the
  example paragraph after it. They show how the merged `Member` drives a node,
  with the method and output names of the merged code.
- `docs/architecture.md`, "Time in, events out": the diagram and its text.
  Check both against the merged code and fix what is wrong. For example, check
  "Nothing outside `core` starts an election" against the split-vote command,
  which the diagram does not show.
- `docs/architecture.md`, "Node roles" (owner decision):
  - keep the Raft state diagram and add a heading or sentence saying that it
    applies to Raft only, with the file that holds its rules;
  - add a second `stateDiagram-v2` for Bully, drawn from the merged
    `internal/core/bully` code, with a line naming the file that holds its
    rules. It shows the states, the two waits of an election if the code still
    has them, and each transition with the message or timer that causes it
    (`Election`, `Answer`, `Coordinator`, `Heartbeat`, `leader-timeout`,
    `answer-wait`, `coordinator-wait`, as merged). It shows halting only if
    Bully halts.

## Acceptance criteria

1. The `readme.md` flowchart and component table match the merged code: each
   arrow between Go components is an import or a call on `main`, and each
   component named exists.
2. The sequence diagram and its example follow one real path through `Member`:
   the calls, the outputs and their order are those of the merged code.
3. The "Time in, events out" diagram and text are true on `main`. If nothing
   in them is wrong, they stay unchanged and the pull request says what was
   checked.
4. The Raft diagram is kept, marked as Raft only, and names the file with its
   rules.
5. Every transition in the Bully diagram is traceable to code, and no state
   change that the code makes is missing. The pull request lists, for each
   transition, the function or `case` that implements it.
6. Every name, file and method in a changed diagram or changed text exists on
   `main`. The pull request body lists them.
7. Every changed mermaid block parses, checked with
   `npx -y @mermaid-js/mermaid-cli` if it is available offline. Otherwise the
   pull request says under `## Unresolved` that rendering was not verified.
8. Only `readme.md` and `docs/architecture.md` change, apart from this item's
   report. Sections that `architecture-protocols` owns ("Go packages",
   "Front end", "Seams", "Rules and what enforces them", "Where to add things",
   the `--protocol` text in `readme.md`) are not rewritten; if one is found
   wrong, the pull request body says so.
9. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Code changes of any kind.
- `docs/decisions.md`, `docs/night-runner.md` and any `docs/**/*-spec.md`,
  `*-plan.md` or `*-requirements.md`.
- `readme.md` outside the two diagrams, the component table and the example
  paragraph.
- Describing unmerged work, for example Bully as selectable if it is not.
- New diagrams other than the Bully state diagram.
- `docs/visualizer-preview.png`.
