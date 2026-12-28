---
id: web-bully-view
status: ready
created: 2026-12-28T16:03:00+08:00
dependsOn: [web-protocol-select]
merge: owner
---
## Goal

Plan step P1-5 of the multi-protocol work, tracked as issue #106 under
issue #90. This file is the whole scope; the issues are background.

After `web-protocol-select`, a Bully cluster is shown in the neutral view. Give
Bully its own view: its words, legend, stats and packets. Bully has no terms, no
votes and no majority, so the page shows none of them.

Scope:

- `web/src/protocols/bully.ts`: the view, next to the lists that are there;
  `index.ts` returns it for `bully`.
- Both dictionaries: `bully.*` keys with the text below.
- `web/src/scene/packet-style.ts` and `packets.ts`: one new style, `crown`.
- `web/src/ui/hud.ts`: a legend icon for it, and the label of the button that
  stops the leader comes from the view.
- `web/src/protocols/types.ts`, `raft.ts` (its stop label) and
  `web/src/style.css`, as these need. Raft looks unchanged.

Text (owner decision for the roles; the rest may be adjusted in review):

| Where | zh-Hant | en |
| --- | --- | --- |
| Subtitle | Bully 選舉 · 每位成員就是一個節點 | Bully election · each member is one node |
| Role `Leader` | 協調者 | Coordinator |
| Role `Candidate` | 選舉中 | Electing |
| Role `Follower` | 成員 | Member |
| Stat, leader | 協調者 | Coordinator |
| Stat, highest live ID | 最高存活編號 | Highest live ID |
| Stop button | 讓協調者下線 | Stop coordinator |
| Legend, countdown | 選舉倒數（沒有協調者時） | Countdown (no coordinator) |
| Legend, `election` | 選舉 Election | Election |
| Legend, `answer` | 回應 Answer | Answer |
| Legend, `coordinator` | 宣告 Coordinator | Coordinator |
| Legend, `heartbeat` | 心跳 Heartbeat | Heartbeat |
| Feed, `election_started` | 成員 {member} 發起選舉 | Member {member} starts an election |
| Feed, `became_leader` | 成員 {member} 成為協調者 | Member {member} becomes coordinator |
| Feed, `became_follower` | 成員 {member} 接受協調者 | Member {member} accepts the coordinator |

The `became_follower` line names no coordinator because the event carries no ID
for it. `stopped`, `quorum_ended` and the running count use the shared keys. The
legend's leader and candidate entries use the role words above, and a stopped
member keeps the shared `hud.legend.down`.

Packets (owner decision): `election` is the letter, `answer` the heart,
`heartbeat` the dot, and `coordinator` a new small crown in the palette's crown
colour.

## Acceptance criteria

1. With `?protocol=bully`, the member labels, the roster, the subtitle, the stop
   button and the legend show the text above in both languages, also after a
   language switch.
2. The legend lists the four member states and the four message kinds, and each
   kind has a distinct icon that matches its packet.
3. The four kinds map to four distinct packet styles. The crown is recognisable
   in flight at 1280 px, is part of `PacketSystem.samples()`, and its flight
   reuses the existing motion.
4. The stats are the coordinator, the highest live ID and the running count.
   Term and majority are not shown, also not in a member label's title. The
   running count is never marked as a problem, because Bully has no quorum. With
   no live member, the highest live ID shows `—`.
5. No split-vote button is shown.
6. The feed shows the lines above, `stopped` and `quorum_ended`, and nothing for
   the other events.
7. The countdown ring runs on a waiting member while no coordinator is alive.
8. In a browser run of five members with `?protocol=bully`, the coordinator stat
   shows member 4; after the stop button is clicked it shows member 3, and the
   highest live ID shows 3.
9. The Raft view is unchanged: the replay harness captures equal the base
   commit's in both languages.
10. Node tests cover the view's stats, poses, packet styles and feed text in both
    languages. No existing test is weakened.
11. No text is cut off and no control leaves the title card or nearly touches its
    border at 375 and 1280 px in either language. The English stop button is
    longer than Raft's, in the row with the member buttons and Restart.
12. The full check of `docs/night-runner.md` section 4.1 passes. Screenshots at
    375 and 1280 px in both languages, during an election and with a coordinator,
    and one of the crown in flight, go under Unresolved for the owner.

## Out of scope

- A Bully scenario button, and reviving a member (issue #107).
- New art besides the crown packet; the cats, poses and themes stay.
- Changes to Go code or events, such as adding the coordinator's ID to
  `became_follower`.
- `readme.md` and `docs/architecture.md`; `docs-bully` updates them.
