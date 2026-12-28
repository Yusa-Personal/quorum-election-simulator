---
item: architecture-protocols
result: done
---
## Summary

`docs/architecture.md` describes the protocol seams as they are on `main`, and
`readme.md` documents `--protocol`.

- Go packages: the diagram and list have `internal/protocol`,
  `internal/protocol/registry`, `internal/core/bully` and `internal/engine`.
- Front end: `protocols/` is in the diagram and the list.
- Seams: `protocol.Node`, `TimerSpec`, `Scenario`, the registry and
  `ProtocolView` are new. The `raft.Output` row says that the type is now
  internal to Raft, behind the adapter in `protocol.go`.
- Rules: domain packages import only `internal/protocol`; the ban on `time`,
  `math/rand`, `sync` and logging stays for `raft`.
- Where to add things: a new entry for a protocol; "A Raft rule" and "An event
  field or type" match the code.
- `readme.md`: `--protocol` for `serve` and `play`, and that the live site has
  no parameter for it.

## Tests run

- A scratch script compared the edges of the package diagram with `go list`
  and those of the front-end diagram with `ALLOWED`: no difference. It also
  checked that every file path in the guide exists.
- All four mermaid diagrams render with `@mermaid-js/mermaid-cli`.
- `play --protocol nosuch` exits with an error that lists `raft`.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
