# i18n replay harness

Checks that the page shows exactly the same text before and after a change, by
replaying one recorded event sequence instead of waiting on a live run (a live
election differs from run to run). CI does not run it: it needs a browser and a
dev server, and it lives outside the `scripts/*.test.mjs` glob.

- `events.json`: one recording from the real `quorum.wasm` of `main` (5 members,
  timeScale 3), split into checkpoints: `round` (a new round), `election`
  (election starts and votes), `leader` (a leader elected), `kill-leader` (a click
  on the kill-leader button, the leader's `stopped` event and the next election)
  and `pause` (a click on the pause button and the paused `clock` event). The
  recording did not reach a halted member. Each event is the exact string the
  simulation produced.
- `record.mjs`: makes `events.json`. Only needed again if the event format changes.
- `replay.mjs`: drives the real page with Playwright and a fake simulation. It
  answers `wasm/quorum.wasm` with an empty module and `wasm/wasm_exec.js` with a
  stub `Go`, and installs a fake `window.quorumSim` that records calls and passes
  on events only when told. At each checkpoint it performs the click, asserts the
  fake was called as recorded (`kill` with the recorded leader, `pause`),
  delivers the events, waits two animation frames and captures the title card
  and legend `innerHTML`, the feed `textContent`, every `title` and `aria-label`
  in the HUD, and every member label's `textContent` and `title`.
- `compare.mjs`: compares two captures in full and prints `identical` or each
  difference.

## Use

From the repository root, serve the page in one shell:

```sh
cd web && npm ci && npm run wasm && npx vite --mode wasm --host 127.0.0.1 --port 18950
```

Then capture each build to compare (check out one, capture, check out the other,
capture; Vite serves the working tree) and compare:

```sh
node scripts/i18n-replay/replay.mjs /tmp/before.json
node scripts/i18n-replay/replay.mjs /tmp/after.json
node scripts/i18n-replay/compare.mjs /tmp/before.json /tmp/after.json
```

`replay.mjs` takes an optional page URL and recording as its second and third
arguments; the defaults are `http://127.0.0.1:18950/?members=5&slowmo=3` and
`events.json` beside it.
