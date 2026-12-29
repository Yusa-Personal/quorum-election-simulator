---
item: bully-engine-test
result: done
---
## Summary

`internal/engine/bully_test.go` runs Bully in virtual time for 1, 3, 5 and 7
members and 1000 seeds each, once without a crash and once with random crashes.
Every run ends with the highest live ID as coordinator.

- The crashes come from a random stream of the seed that the engine does not
  use: none to all but one of the members, in the first 12 s.
- The check covers the final status of each live member, a halt, and the time
  of the last status change after the last crash. Each run goes on for 15 s
  after the last crash, 10 s longer than the limit of 5000 ms.
- A failure names the size, the seed and the crashes.
- The check reports a stand-in protocol in which each member makes itself
  leader, and one that settles 1 ms too late.
- `testdata/bully_3_members.golden` holds a run in which the coordinator
  crashes. `checkGolden` in `raft_test.go` compares both golden files; the Raft
  file is unchanged.

No code outside tests changes.

## Tests run

- No seed broke a criterion. The slowest run settled 4154 ms after the last
  crash. The item's trial measured 3995 ms with other crashes.
- Crashes during an election: 46 of 1041 with 3 members, 125 of 1980 with 5, and
  292 of 2966 with 7. With 1 member no crash is possible.
- The new tests take about 1.2 s without `-race`.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
