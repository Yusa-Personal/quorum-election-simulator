---
item: web-protocol-scene
result: done
---
## Summary

The 3D scene no longer knows Raft's message kinds or roles. The protocol view
maps them, and Raft looks as before.

- `web/src/protocols/`: the view has `packetStyle(kind, granted)` and
  `pose(role)`. An unknown kind gives the neutral style.
- New `web/src/scene/packet-style.ts`: the style ids and the fallback to the
  neutral one.
- `web/src/scene/packets.ts`: styles keyed by look, and a neutral style, a
  small sand-coloured ball. `spawn` always draws something.
- `web/src/scene/mochi.ts` and `web/src/scenery/kit.ts`: take a pose and a
  label key. A stopped member shows `Down`, decided by `alive`.
- `web/src/main.ts` and `web/src/concepts.ts` pass on what the view returns.

## Tests run

- New `scripts/web-packet-style.test.mjs`: the style of each kind for both
  values of `granted`, the pose and label key of each role, and the neutral
  fallback for unknown kinds and style ids.
- The replay harness against the base commit, in both languages, and a scratch
  copy that also captures label classes and switches the language at each
  checkpoint (results in the pull request body).
- A scratch script through Vite's `ssrLoadModule`: a packet of an unknown kind
  and one with an unknown style id each add one neutral object to the scene.
- The full check of section 4.1 runs on the tip (results in the pull request
  body).

## Questions
