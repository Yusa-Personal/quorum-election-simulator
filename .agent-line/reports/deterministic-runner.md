---
item: deterministic-runner
result: done
---
## Summary

New package `internal/engine`: `Run(Config)` drives one `protocol.Node` per
member on a single thread in virtual time and returns a `Trace`. The same
`Config` always gives the same trace.

- Events run by time, then in queue order: stops, member starts in ascending ID
  order, then what the outputs cause. A stop at time 0 therefore comes before
  the member's start.
- All random values come from one `math/rand/v2` PCG source made from the seed.
  Fixed durations and latencies draw nothing.
- `Trace.Encode` gives one line per record. A message's payload appears only as
  the protocol's `DescribeMessage` result.

Choices the item leaves open:

- Events due exactly at the end time still run.
- A cancel is recorded when the timer was armed, and always for the `Countdown`
  timer, as the live runtime reports it.
- Outputs after a `Halt` in the same call are not executed. The change of
  status that comes with the halt is recorded.
- An invalid `Config` gives an error. A timer name that the protocol does not
  declare panics, as in `internal/core`.

`docs/architecture.md` is unchanged, because `architecture-protocols` has not
merged.

## Tests run

- `internal/engine` tests natively with `-race`, and as WebAssembly with the
  item's command: all pass, the golden trace included. The WebAssembly run
  needed a reduced environment (`env -i HOME PATH`), because the sandbox's
  environment is larger than the Go WebAssembly loader accepts.
- Safety test: no term with two leaders for 3, 5 and 7 members over 1,000 seeds
  each. Every seed elected another leader after the stop.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
