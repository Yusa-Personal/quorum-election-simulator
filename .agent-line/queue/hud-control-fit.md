---
id: hud-control-fit
status: ready
created: 2026-12-25T02:10:00+08:00
dependsOn: []
merge: owner
---
## Goal

Fix two small layout issues the owner found in a Chrome check of `main` at
`f568b32` (both already present at `ac70ec6`, before pull request 133):

- At 1280x800 the slow-motion row of the title card (the `.controls` row
  holding the 1x to 20x `.segmented` group and the pause button,
  `data-action="pause"`, built in `web/src/ui/hud.ts`) is wider than the
  card's content box: by 9 px in Chinese and 15 px in English. The buttons
  stay inside the panel, but the English Pause button nearly touches the
  right border. `.controls` does not wrap above 640 px, and
  `html[lang="en"] .controls` in `web/src/style.css` only tightens the gap
  and button padding.
- At 375x812 in English, the collapsed event feed (`.feed.collapsed`, phone
  layout in the `max-width: 640px` block) shows only the latest line, and
  `.feed-list li` is single-line with `text-overflow: ellipsis`, so
  "Member N becomes leader with N votes" loses the vote count (23 px too
  wide). Owner decision: in the phone layout, while the feed is collapsed,
  let that one visible line wrap to at most two lines. The expanded feed and
  the desktop feed keep one line with an ellipsis.

## Acceptance criteria

1. At 1280x800, in both `?lang=zh-Hant` and `?lang=en`, each `.controls` row
   in `.title-card` has `scrollWidth <= clientWidth`, and every `button` and
   `.segmented` in it has its bounding box inside the row's content box.
   Report the overflow before (expected 9 px and 15 px for the slow-motion
   row) and after.
2. The desktop fix does not widen `.title-card` (the comment above
   `html[lang="en"] .controls` explains that a wider card covers member
   numbers), hides no control, and changes no button text, `data-action` or
   dictionary entry. At 1280x800 the bounding box of `.title-card` is the
   same before and after in both languages.
3. At 375x812, with the feed collapsed, the latest feed line shows its whole
   text in both languages: it wraps to at most two lines, nothing is cut
   (`scrollWidth <= clientWidth` and `scrollHeight <= clientHeight` on that
   `li`), and the feed toggles stay on the same row as before or are placed
   so that they are fully visible. Lines that fit on one line look as before.
4. The expanded feed (phone and desktop) and the desktop collapsed feed keep
   `white-space: nowrap` with an ellipsis: their `li` heights at 375x812 and
   1280x800 are the same before and after.
5. At 320x640 and 375x812, `document.documentElement.scrollWidth <=
   innerWidth`, and the bounding boxes of the `.title-card` buttons are the
   same before and after in both languages.
6. Measure with the replay harness in `scripts/i18n-replay/` (see its
   README), so both sides show the same election: use the `leader`
   checkpoint for the feed, served with
   `cd web && npm ci && npm run wasm && npx vite --mode wasm --host 127.0.0.1 --port 18950`
   (Playwright, `chromium.launch()`, 90 s timeouts). Give every number for
   `main` and the branch in the pull request body.
7. Only `web/src/style.css` changes, apart from this item's report. The full
   check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Dictionary text in `web/src/i18n/` (the owner chose wrapping over shorter
  English wording), `web/src/ui/hud.ts` markup, and new controls.
- New breakpoints, the card width, the dock and legend layout, the member
  labels and the 3D scene.
- Judging how it looks. A run cannot do that: list under `## Unresolved` that
  the owner should compare before and after screenshots at 375x812 (feed
  collapsed and expanded) and 1280x800, in both languages.
