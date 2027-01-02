import { leaderStat, reviveView } from "./shared";
import type { FeedLine, PacketStyleId, ProtocolView, RolePose, Stat } from "./types";

// Mirror Roles, MessageKinds and how a member revives in bully.Protocol of internal/core/bully/bully.go.
// The contract test in internal/core reads all three from this file as written.
export const ROLES = ["Follower", "Candidate", "Leader"];
export const MESSAGE_KINDS = ["election", "answer", "coordinator", "heartbeat"];
export const REVIVE_MODE = "fresh" as const;

/**
 * Bully leader election: the live member with the highest ID coordinates. It has no terms, no
 * votes and no majority, so the view names none of them.
 */
export const bully: ProtocolView = {
  id: "bully",
  name: "Bully",
  subtitleKey: "bully.subtitle",
  memberTitleKey: "member.name",
  stopLeaderKey: "bully.stopLeader",
  reviveMode: REVIVE_MODE,
  ...reviveView(REVIVE_MODE),

  stats(state): Stat[] {
    const live = state.members.filter((m) => m.alive).map((m) => m.id);
    return [
      { ...leaderStat(state), labelKey: "bully.stat.leader" },
      { id: "highest", labelKey: "bully.stat.highest", value: live.length ? String(Math.max(...live)) : "—" },
      // Never a warning: any number of live members can elect a coordinator.
      { id: "alive", labelKey: "hud.stat.alive", value: `${state.aliveCount} / ${state.size}` },
    ];
  },

  legend: [
    { column: "members", icon: "leader", key: "bully.role.leader" },
    { column: "members", icon: "candidate", key: "bully.role.candidate" },
    { column: "members", icon: "countdown", key: "bully.legend.countdown" },
    { column: "members", icon: "down", key: "hud.legend.down" },
    { column: "messages", icon: "ask", key: "bully.legend.election" },
    { column: "messages", icon: "yes", key: "bully.legend.answer" },
    { column: "messages", icon: "crown", key: "bully.legend.coordinator" },
    { column: "messages", icon: "beat", key: "bully.legend.heartbeat" },
  ],

  feed(e): FeedLine | null {
    switch (e.type) {
      case "election_started":
        return { key: "bully.log.electionStarted", params: { member: e.member }, tone: "info" };
      case "became_leader":
        return { key: "bully.log.becameLeader", params: { member: e.member }, tone: "good" };
      case "became_follower":
        return { key: "bully.log.becameFollower", params: { member: e.member }, tone: "info" };
      case "stopped":
        return { key: "log.stopped", params: { member: e.member }, tone: "bad" };
      case "revived":
        return { key: "bully.log.revived", params: { member: e.member }, tone: "good" };
      case "quorum_ended":
        return { key: "log.quorumEnded", params: {}, tone: "bad" };
      default:
        return null;
    }
  },

  packetStyle(kind): PacketStyleId {
    switch (kind) {
      case "election":
        return "letter";
      case "answer":
        return "heart";
      case "coordinator":
        return "crown";
      case "heartbeat":
        return "dot";
      default:
        return "neutral";
    }
  },

  pose(role): RolePose {
    switch (role) {
      case "Leader":
        return { pose: "leader", labelKey: "bully.role.leader" };
      case "Candidate":
        return { pose: "candidate", labelKey: "bully.role.candidate" };
      default:
        return { pose: "follower", labelKey: "bully.role.follower" };
    }
  },

  scenarios: { splitVote: { offered: false } },
};
