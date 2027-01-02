import type { ClusterState } from "../sim/state";
import type { LegendEntry, ProtocolView, ReviveMode, Stat } from "./types";

/** The leader's cell: who leads, or that an election is under way while anyone runs. */
export function leaderStat(state: ClusterState): Stat {
  const leader = state.leader;
  return {
    id: "leader",
    labelKey: "hud.stat.leader",
    value: leader ? { key: "member.name", params: { id: leader.id } } : state.aliveCount ? { key: "hud.leader.electing" } : "—",
    crown: !!leader,
    pending: !leader,
  };
}

/**
 * Whether a click on a stopped member brings it back, and the tip that says so. Whatever the mode,
 * Go also needs another live member.
 */
export function reviveView(mode: ReviveMode): Pick<ProtocolView, "tipKey" | "canRevive"> {
  const revives = mode !== "none";
  return {
    tipKey: revives ? "hud.tip.revive" : "hud.tip",
    canRevive: (state, m) => revives && !m.alive && state.aliveCount > 0,
  };
}

/** The legend's lines for the member states, which every protocol shows alike. */
export const MEMBER_LEGEND: readonly LegendEntry[] = [
  { column: "members", icon: "leader", key: "hud.legend.leader" },
  { column: "members", icon: "candidate", key: "hud.legend.candidate" },
  { column: "members", icon: "countdown", key: "hud.legend.countdown" },
  { column: "members", icon: "down", key: "hud.legend.down" },
];
