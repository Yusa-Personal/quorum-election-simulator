---
item: protocol-persist-raft
result: done
---
## Summary

The original run stopped before implementation because the queue item lacked
full test paths. PR #169 supplied the paths. Interactive work on the original
branch now adds ordered Raft persistence, validated restore and engine revival.

The engine keeps a separate durable byte slice per member. This models a crash
in virtual time. Live members, disk storage and the browser remain unchanged.

## Checks

- Formatting, Go vet (native and WASM), Go race tests, 124 script tests,
  npm ci, build:pages and build passed locally.
- The crash tests replay eligible first-leader and first-grant events for
  1,000 seeds each at 3, 5 and 7 members. A voter interrupted before its reply
  arrives rejects a competing candidate. Deliberately forgetting state in
  that same scenario triggers the double-vote detector.
- The Raft golden trace gained three persisted records. Bully is unchanged.

## Review

Review the current commit on GitHub before merging. The live runtime still
does not support Raft revival.
