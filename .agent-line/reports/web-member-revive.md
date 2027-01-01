---
item: web-member-revive
result: done
---
## Summary

Under Bully, clicking a stopped cat brings it back. Under Raft and in the neutral
view a stopped cat stays unclickable.

- `raft.ts` and `bully.ts` export `FRESH_REVIVE`. `reviveView` in `shared.ts`
  turns it into the view's `canRevive` and `tipKey`; the neutral view passes false.
- `main.ts` uses `canRevive` for the click, the pointer cursor and the hover, so
  none of them applies when no member is alive. `mochi.ts` shows the hover on a
  stopped member that can be revived.
- Bully's view writes the `revived` feed line. The tip follows the view and the
  language.
- `TestProtocolContractViews` compares `FRESH_REVIVE` with `Protocol.FreshRevive`.
- `readme.md` and `docs/architecture.md` describe the control, the command, route
  and event, and why Raft does not have it.

No existing test expected that `revived` writes no line, so none had to be updated.
The new Node tests are in `scripts/web-member-revive.test.mjs`.

## Tests run

- Browser, five members, 1280 px, on the static build with `?protocol=bully` and
  with `serve --protocol bully`: stopping member 4 made member 3 coordinator, a drag
  from the stopped member sent nothing, and a click brought member 4 back as
  coordinator. The member labels stayed the same elements.
- With all members stopped (under `serve`), and over a stopped member under Raft
  (static build): no pointer cursor. The click under Raft sent nothing.
- The tip fits at 375 and 1280 px in both languages.
- The replay harness captures of the Raft view equal the base commit's in both
  languages.
- With both `FRESH_REVIVE` values swapped, the contract test failed for both
  protocols (output in the pull request body).
- The full check of section 4.1 runs on the tip (results in the pull request body).

## Questions
