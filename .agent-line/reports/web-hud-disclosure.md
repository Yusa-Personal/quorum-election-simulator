---
item: web-hud-disclosure
result: done
---
## Summary

The title card now holds the masthead, the language button, the stats and one
row of actions: pause, the filled stop button, the split vote where the protocol
offers it, and a button with the connection dot and the effective speed. That
button opens the settings below the card: members, restart, slow-mo, a switch
for slow elections, and the source and connection line. The roster is gone.

The legend opens from a button in the bottom right corner. Both popovers close
on their button, on a press outside and on Escape, and only one is open at a
time on every screen size. The feed starts as its latest line everywhere. On
phones that line may take two rows, as before, so that its end is not cut.
The empty-feed text comes from the dictionaries.

On wide screens the stage shift follows the size of the title card. On phones
the stage is centered between the card and the dock, legend button included.

`web/e2e/pages.spec.ts`, which the item does not name, looked for the roster; it
now expects the five member labels. `web/e2e/hud.spec.ts` is new and covers the
popovers, switch, feed and language at 1280 px and 375 px.

`docs/architecture.md` is out of scope and was not changed.

## Tests run

- `npm run test:pages`: 3 tests passed.
- A script measured every visible HUD control, text and panel at 375 px and
  1280 px, in both languages, for Raft and Bully, with the default layout, the
  settings and the legend open: nothing is cut off or leaves its panel.
- In a browser, a click stops a live cat under Raft and Bully, and a second
  click brings it back under Bully only.

The full check on the final commit is in the pull request.

## Questions
