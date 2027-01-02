import { MEMBER_LEGEND, leaderStat, reviveView } from "./shared";
import type { FeedLine, ProtocolView, RolePose } from "./types";

/**
 * The view of a protocol that has none of its own. It shows only what holds for any leader
 * election, so nothing about terms, votes or a majority, and names the protocol by its id.
 */
export function neutralView(id: string): ProtocolView {
  return {
    id,
    name: id,
    subtitleKey: "neutral.subtitle",
    memberTitleKey: "member.name",
    stopLeaderKey: "hud.killLeader",
    reviveMode: "none" as const, // Whether the protocol lets a member start again is unknown here
    ...reviveView("none"),

    stats: (state) => [
      leaderStat(state),
      // Never a warning: how many members the protocol needs is unknown here.
      { id: "alive", labelKey: "hud.stat.alive", value: `${state.aliveCount} / ${state.size}` },
    ],

    legend: [...MEMBER_LEGEND, { column: "messages", icon: "no", key: "neutral.legend.message" }],

    feed(e): FeedLine | null {
      switch (e.type) {
        case "election_started":
          return { key: "neutral.log.electionStarted", params: { member: e.member }, tone: "info" };
        case "became_leader":
          return { key: "neutral.log.becameLeader", params: { member: e.member }, tone: "good" };
        case "stopped":
          return { key: "log.stopped", params: { member: e.member }, tone: "bad" };
        case "quorum_ended":
          return { key: "log.quorumEnded", params: {}, tone: "bad" };
        default:
          return null;
      }
    },

    packetStyle: () => "neutral",

    pose(role): RolePose {
      switch (role) {
        case "Leader":
          return { pose: "leader", labelKey: "role.leader" };
        case "Candidate":
          return { pose: "candidate", labelKey: "role.candidate" };
        default:
          return { pose: "follower", labelKey: "role.follower" };
      }
    },

    scenarios: { splitVote: { offered: false } },
  };
}
