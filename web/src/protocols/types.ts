import type { MessageKey, MessageParams } from "../i18n/index";
import type { Role, SimEvent } from "../sim/events";
import type { ClusterState, MemberState } from "../sim/state";

/** A dictionary entry and its parameters. The page resolves it, again after a change of language. */
export interface TextRef {
  key: MessageKey;
  params?: MessageParams;
}

/** One cell of the title card. */
export interface Stat {
  /** The HUD's name for the cell. */
  id: "term" | "leader" | "highest" | "alive" | "majority";
  labelKey: MessageKey;
  /** A plain string reads the same in every language, such as a number. */
  value: string | TextRef;
  /** Shows the crown before the value. */
  crown?: boolean;
  /** Marks a value that is still being decided. */
  pending?: boolean;
  /** Marks a value that is a problem for the cluster. */
  warn?: boolean;
}

/** One line of the legend, in the column of member states or of messages. */
export interface LegendEntry {
  column: "members" | "messages";
  /** The HUD's name for the icon. */
  icon: "leader" | "candidate" | "countdown" | "down" | "ask" | "yes" | "no" | "crown" | "beat";
  key: MessageKey;
}

export interface FeedLine {
  key: MessageKey;
  params: MessageParams;
  tone: "info" | "vote" | "good" | "bad";
}

/** What a message in flight looks like. */
export type PacketStyleId = "letter" | "heart" | "crown" | "pebble" | "dot" | "small-dot" | "neutral";

/** How a live member shows its role: the pose of its cat and the label under its name. */
export interface RolePose {
  pose: "leader" | "candidate" | "follower";
  labelKey: MessageKey;
}

/**
 * How a stopped member may start again: not at all, with a fresh state that remembers nothing, or
 * from the state it persisted.
 */
export type ReviveMode = "none" | "fresh" | "persisted";

/** What the page shows for one protocol. It holds dictionary keys, never resolved text. */
export interface ProtocolView {
  id: string;
  /** The protocol's name, the same in every language. */
  name: string;
  subtitleKey: MessageKey;
  /** The title of a member's label; its text may use {id} and {term}. */
  memberTitleKey: MessageKey;
  /** The title instead while a click can bring the stopped member back, if the view has its own. */
  reviveTitleKey?: MessageKey;
  /** The label of the button that stops the leader. */
  stopLeaderKey: MessageKey;
  /** The tip under the legend: what a click on a member does, and how to move the view. */
  tipKey: MessageKey;
  reviveMode: ReviveMode;
  /** Whether a click can bring member m back: it has stopped, reviveMode allows it, and another member is alive. */
  canRevive(state: ClusterState, m: MemberState): boolean;
  /** The stat cells for a state. Their ids, order and labels are the same for every state. */
  stats(state: ClusterState): Stat[];
  legend: readonly LegendEntry[];
  /** The feed line of an event, or null for an event that writes none. */
  feed(e: SimEvent): FeedLine | null;
  /** The look of a message; neutral for a kind the protocol does not know. */
  packetStyle(kind: string, granted: boolean): PacketStyleId;
  pose(role: Role): RolePose;
  scenarios: {
    splitVote:
      | {
          offered: true;
          key: MessageKey;
          titleKey: MessageKey;
          /** Whether the scenario can run in this state. */
          canRun(state: ClusterState): boolean;
        }
      | { offered: false };
  };
}
