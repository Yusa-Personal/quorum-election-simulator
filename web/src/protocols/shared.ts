import type { ClusterState } from "../sim/state";
import type { LegendEntry, Stat } from "./types";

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

/** The legend's lines for the member states, which every protocol shows alike. */
export const MEMBER_LEGEND: readonly LegendEntry[] = [
  { column: "members", icon: "leader", key: "hud.legend.leader" },
  { column: "members", icon: "candidate", key: "hud.legend.candidate" },
  { column: "members", icon: "countdown", key: "hud.legend.countdown" },
  { column: "members", icon: "down", key: "hud.legend.down" },
];
