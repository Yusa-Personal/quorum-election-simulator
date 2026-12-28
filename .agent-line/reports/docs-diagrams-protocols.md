---
item: docs-diagrams-protocols
result: done
---
## Summary

The mermaid diagrams in `readme.md` and `docs/architecture.md` match the
protocol packages on `main`.

- `readme.md`, "Run modes and layers": the flowchart and the component table
  have the protocol interface, the registry and `internal/core/bully`. Bully
  is shown as not in the registry, so not selectable.
- `readme.md`, "From an event to its effects": the sequence diagram and its
  example follow a Raft election timeout from `Member` through the adapter to
  `raft.Node` and back.
- `docs/architecture.md`, "Time in, events out": the diagram shows `Kill` and
  `SplitVote`, and the text no longer says that nothing outside `core` starts
  an election. The rest was correct and is unchanged.
- `docs/architecture.md`, "Raft node roles": marked as Raft only, with the
  file that holds its rules. The diagram is unchanged.
- `docs/architecture.md`, "Bully node roles": new state diagram.

## Tests run

- Every mermaid block of both files renders with `@mermaid-js/mermaid-cli`.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
