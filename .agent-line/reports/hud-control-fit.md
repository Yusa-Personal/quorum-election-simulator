---
item: hud-control-fit
result: done
---
## Summary

Both fixes are in `web/src/style.css`.

- Above 640 px the six slow-motion presets have 5 px side padding instead of
  8 px and a 28 px minimum width. At 1280x800 the slow-motion row goes from
  355/346 (Chinese) and 361/346 (English) `scrollWidth/clientWidth` to 346/346
  in both. With the wider "Resume" button of a paused clock, English goes from
  372/346 to 346/346. The card box does not change.
- In the phone layout the collapsed feed's one visible line wraps to at most
  two lines. At 375x812 "Member 2 becomes leader with 3 votes" goes from
  245/222 to 222/222, with nothing cut. Lines that fit on one line keep their
  height of 24.75 px.

With a two-line message the collapsed feed is 13.5 px taller, and the toggles
stay fully visible beside the line. The scene is framed from the feed's
collapsed height when the window or the title card changes size, so its centre
can differ by about 7 px if that happens while a two-line message shows.

At 320x640 one English line, "All members have stopped; a new round starts
shortly", needs three lines and ends in an ellipsis after the second.

## Tests run

- A Playwright script with the recording and the fake simulation of
  `scripts/i18n-replay/`, played up to the `leader` checkpoint, on the base
  commit and on this change: 1280x800, 375x812 and 320x640, both languages
  (every number is in the pull request body).
- The full check of `docs/night-runner.md` section 4.1 (see the pull request
  body).

## Questions
