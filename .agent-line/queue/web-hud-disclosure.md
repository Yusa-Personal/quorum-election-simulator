---
id: web-hud-disclosure
status: ready
created: 2026-12-30T19:04:00+08:00
dependsOn: [web-member-revive]
merge: runner
---
## Goal

Track issue #158: refactor the visualizer HUD's information hierarchy and
progressive disclosure to align with Apple Human Interface Guidelines (Clarity,
Deference, Progressive Disclosure), giving the 3D scene substantially more
breathing room on both desktop and mobile while keeping every existing control
reachable and preserving the ivory-parchment storybook visual theme. This file
is the whole scope; the issues are background.

Today the top-left `.title-card` stacks seven bands (masthead, stats, redundant
`.roster` circles, member-count + restart + stop-leader row, 6-option slow-mo +
pause row, dark-filled `Slow elections` + `Split vote` row, and `.conn` status
line repeating speed/paused state), while on desktop both `.feed` and `.legend`
stay permanently expanded across the bottom edge and `.feed-list:empty::before`
hardcodes Traditional Chinese text in CSS.

Scope:

- `web/src/ui/hud.ts`, `web/src/style.css`, `web/src/main.ts`,
  `web/src/scene/stage.ts`, `web/src/i18n/zh-Hant.ts`, `web/src/i18n/en.ts`,
  and Node tests (`scripts/web-hud.test.mjs`, `scripts/web-i18n.test.mjs`):
  1. **Slim top-left status card**:
     - Keep the masthead (title + subtitle/protocol context), the `EN` / `中`
       language toggle, and the protocol KPI `.stats` strip.
     - Remove the non-interactive `.roster` strip from the always-visible top
       card (3D cat poses and `.member-label` pills already show each member's
       state; remove dead `.roster` rules, drop unused `HudView.pose` from
       `HudView` while keeping `ProtocolView.pose` for `main.ts`, and remove
       unused `hud.roster.label` key from both dictionaries).
  2. **Focused primary action bar with a single primary CTA**:
     - Below `.stats`, show one compact primary action row containing:
       - `Pause` / `Resume` button,
       - the single primary filled CTA (`Stop leader` / `Stop coordinator`,
         keeping the protocol view's label from `web-bully-view`),
       - the optional secondary scenario button (`Split vote` when offered by
         the active view),
       - a compact live-speed/settings chip (e.g., displaying the current
         effective factor such as `3×` / `9×` with a gear/sliders icon and
         connection indicator dot) that toggles the Settings/Playback popover.
     - Do not show a competing dark filled button for `Slow elections` in the
       always-visible card.
  3. **On-demand Settings / Playback popover**:
     - Toggled by the settings chip (`aria-expanded`, `aria-controls`),
       positioned out of `.title-card`'s layout flow (for example
       `position: absolute` or as a sibling inside `#hud`) so opening or
       closing the popover never triggers `.title-card`'s `ResizeObserver` or
       jumps the 3D camera, and dismissible by clicking the chip again,
       clicking outside the popover, or pressing `Escape`.
     - On small screens, keep the Settings / Playback popover and the Legend
       popover mutually exclusive (opening one closes the other) with
       `aria-expanded` kept accurate on both triggers.
     - Contains:
       - `Members` (`3 / 5 / 7` segmented control) and `Restart`,
       - `Slow-mo` (`1× 2× 3× 5× 10× 20×` segmented control),
       - `Slow elections` styled as a clear toggle switch row (`role="switch"`,
         `aria-checked`) rather than a competing dark primary button,
       - the compact source and connection status line (removing duplicated
         paused/speed wording that the primary action bar already shows).
     - Structure the popover with clean section spacing so a later item
       (`web-checkpoint`) can append a Checkpoint / Recovery section without
       redesigning the card.
  4. **Consistent progressive disclosure on desktop and mobile**:
     - Default `.legend` to closed on **desktop as well as mobile**, opened on
       demand via a corner toggle button (`Legend` / `圖例`, dismissible via
       toggle, outside click, or `Escape`), freeing the bottom-right quadrant.
       Preserve the protocol view's legend entries, icons (including Bully's
       crown), and view-driven tip text.
     - Default `.feed` to the compact 1-line latest-event ticker on **desktop
       as well as mobile**, expandable with one click on its toggle button to
       show the full recent feed list (`FEED_LIMIT`).
  5. **Localize the empty-feed placeholder**:
     - Remove the hardcoded Chinese string `"等待第一個事件…"` from
       `web/src/style.css` (`.feed-list:empty::before`). Bind a localized
       `hud.feed.empty` key through `Hud` (for example via `data-empty` with
       `content: attr(data-empty);`) so switching between `zh-Hant` and `en`
       updates the empty-feed placeholder live.
  6. **3D stage framing**:
     - Update `Stage.resize()` (`reserveHud` offset in `web/src/scene/stage.ts`)
       and `freeBand()` (`web/src/main.ts`) to measure the actual updated
       top/bottom HUD elements (not stale selectors) and fit the slimmer top
       card and collapsed bottom dock cleanly on both desktop (1280 px) and
       mobile (375 px).
- Preserve all web architecture invariants:
  - `web/src/ui/` imports only from `sim/` and `i18n/`
    (`scripts/web-import-direction.test.mjs`).
  - `zh-Hant.ts` and `en.ts` have identical flat dotted lowerCamelCase keys and
    matching `{placeholders}` (`scripts/web-i18n.test.mjs`); remove any
    orphaned i18n keys (such as `hud.roster.label` and any removed status keys)
    from both dictionaries.
  - Keep `formatFactor` exported from `web/src/ui/hud.ts` and keep `hud.ts`
    DOM-free at import time (`scripts/web-hud.test.mjs`).
  - Note: because this item intentionally redesigns the HUD layout, Raft's
    visual replay harness baseline is not expected to match pre-redesign
    captures.

## Acceptance criteria

1. On desktop (1280×800) and mobile (375×812), in both `zh-Hant` and `en`, for
   both Raft and Bully (`?protocol=bully`):
   - Initial load shows the slim top-left card (masthead, `EN`/`中`, KPI stats,
     single primary action row), the collapsed 1-line event ticker, and the
     legend toggle button (legend popover closed by default).
   - No `.roster` strip is rendered.
   - Only the stop-leader/stop-coordinator button uses the primary filled CTA
     style in the visible card.
   - No text is cut off and no control overflows or clips its panel border.
2. Opening the Settings / Playback popover exposes member count (`3/5/7`),
   `Restart`, `Slow-mo` (`1×–20×`), the `Slow elections` switch (`role="switch"`,
   `aria-checked`), and the source/connection status; all controls act on the
   live simulation and reflect clock events just as before.
3. Both the Settings / Playback popover and the Legend popover close on
   repeated toggle click, outside click, and `Escape` key. Expanding the feed
   shows up to `FEED_LIMIT` entries and collapsing returns to the 1-line ticker.
4. Switching language with the `EN` / `中` button updates every visible and
   popover label, switch label, aria-label, legend tip, and the empty-feed
   placeholder without reloading the page. When the feed is empty in English,
   no Chinese placeholder text appears.
5. Clicking a live cat still stops it, and under Bully clicking a stopped cat
   still revives it (`web-member-revive` behavior is unchanged).
6. Node tests (`scripts/web-hud.test.mjs`, `scripts/web-i18n.test.mjs`,
   `scripts/web-import-direction.test.mjs`, `scripts/web-protocols.test.mjs`)
   pass without weakening any assertion.
7. The full check of `docs/night-runner.md` section 4.1 passes. Browser
   screenshots at 375 px and 1280 px in both languages (default collapsed
   layout, Settings popover open, and Legend popover open, covering both Raft
   and Bully) go under `Unresolved` for the owner.

## Out of scope

- Any Go code changes or protocol rule changes.
- Enabling click-to-revive on Raft (`web-raft-revive`).
- Checkpoint save/restore/export/import controls (`web-checkpoint`).
- New 3D models, scenery themes, or packet visuals.
- `readme.md`, `docs/architecture.md`, and `docs/decisions.md`.
