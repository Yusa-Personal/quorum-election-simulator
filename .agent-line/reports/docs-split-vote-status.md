---
item: docs-split-vote-status
result: done
---
## Summary

Corrected the three sentences that still called the two-candidate scenario
planned:

- `readme.md`, "Status and limitations": the two-candidate bullet now ends
  "Implemented on `main`, not yet released." in place of "Still planned."
- `readme.md`, "Further reading": the "Simulation clock design" entry now ends
  "and automatic slow motion during elections and the two-candidate scenario
  (both on `main`, not yet released)."
- `docs/architecture.md`, "Run modes": removed the clause "; its pull request
  4 is still planned." so the sentence ends with a full stop after the link.

No other file changes. No link target changes.

## Tests run

- `grep -n -i "planned" readme.md docs/architecture.md` prints nothing.
- The full check of `docs/night-runner.md` section 4.1 runs on the tip. Its
  results are in the pull request body.

## Questions
