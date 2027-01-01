---
item: docs-bully
result: done
---
## Summary

- `readme.md` presents Raft (the default) and Bully, documents `--protocol` and
  `?protocol=`, says what the page shows with Bully, states Bully's election
  rules and timers, and marks the statements that hold for Raft only. The
  limitations cover Bully's missing quorum and reviving a stopped member.
- `docs/architecture.md` has Bully in the registry in its package diagram,
  describes both views and the neutral one, the contract test per protocol and
  what a new protocol must provide for it, and lists the split vote and revive
  commands under "Run modes".
- No code changed. No mismatch was found in the code.

## Tests run

- The full check of `docs/night-runner.md` section 4.1.
- `go list` for the package diagram.
- `@mermaid-js/mermaid-cli` on every mermaid block of both files.
- `play --protocol bully` with five members, stopping them one by one, and
  `play --protocol nope`.

## Questions
