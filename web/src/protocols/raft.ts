import { MEMBER_LEGEND, leaderStat, reviveView } from "./shared";
import type { FeedLine, PacketStyleId, ProtocolView, RolePose, Stat } from "./types";

// Mirror Roles, MessageKinds and how a member revives in raft.Protocol of internal/core/raft/protocol.go.
// The contract test in internal/core reads all three from this file as written.
export const ROLES = ["Follower", "Candidate", "Leader"];
export const MESSAGE_KINDS = ["request_vote", "vote_reply", "heartbeat", "heartbeat_reply"];
export const REVIVE_MODE = "persisted" as const;

/** Raft leader election. */
export const raft: ProtocolView = {
  id: "raft",
  name: "Raft",
  subtitleKey: "raft.subtitle",
  memberTitleKey: "member.title",
  reviveTitleKey: "raft.member.reviveTitle",
  stopLeaderKey: "hud.killLeader",
  reviveMode: REVIVE_MODE,
  ...reviveView(REVIVE_MODE),

  stats(state): Stat[] {
    return [
      { id: "term", labelKey: "hud.stat.term", value: String(state.term) },
      leaderStat(state),
      {
        id: "alive",
        labelKey: "hud.stat.alive",
        value: `${state.aliveCount} / ${state.size}`,
        warn: state.aliveCount < state.majority,
      },
      { id: "majority", labelKey: "raft.stat.majority", value: { key: "raft.votes", params: { n: state.majority } } },
    ];
  },

  legend: [
    ...MEMBER_LEGEND,
    { column: "messages", icon: "ask", key: "raft.legend.requestVote" },
    { column: "messages", icon: "yes", key: "raft.legend.voteYes" },
    { column: "messages", icon: "no", key: "raft.legend.voteNo" },
    { column: "messages", icon: "beat", key: "raft.legend.heartbeat" },
  ],

  feed(e): FeedLine | null {
    switch (e.type) {
      case "election_started":
        return { key: "raft.log.electionStarted", params: { member: e.member, term: e.term }, tone: "info" };
      case "vote_granted":
        return { key: "raft.log.voteGranted", params: { member: e.member, peer: e.peer }, tone: "vote" };
      case "became_leader":
        return { key: "raft.log.becameLeader", params: { member: e.member, votes: e.votes }, tone: "good" };
      case "lost_quorum":
        return { key: "raft.log.lostQuorum", params: { member: e.member }, tone: "bad" };
      case "halted":
        return { key: "raft.log.halted", params: { member: e.member }, tone: "bad" };
      case "stopped":
        return { key: "log.stopped", params: { member: e.member }, tone: "bad" };
      case "revived":
        return { key: "raft.log.revived", params: { member: e.member }, tone: "good" };
      case "quorum_ended":
        return { key: "log.quorumEnded", params: {}, tone: "bad" };
      default:
        return null;
    }
  },

  packetStyle(kind, granted): PacketStyleId {
    switch (kind) {
      case "request_vote":
        return "letter";
      case "vote_reply":
        return granted ? "heart" : "pebble";
      case "heartbeat":
        return "dot";
      case "heartbeat_reply":
        return "small-dot";
      default:
        return "neutral";
    }
  },

  pose(role): RolePose {
    switch (role) {
      case "Leader":
        return { pose: "leader", labelKey: "raft.role.leader" };
      case "Candidate":
        return { pose: "candidate", labelKey: "raft.role.candidate" };
      default:
        return { pose: "follower", labelKey: "raft.role.follower" };
    }
  },

  scenarios: {
    splitVote: {
      offered: true,
      key: "raft.splitVote",
      titleKey: "raft.splitVote.title",
      canRun: (state) => state.canSplitVote,
    },
  },
};
