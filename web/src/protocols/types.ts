import type { MessageKey, MessageParams } from "../i18n/index";
import type { SimEvent } from "../sim/events";
import type { ClusterState } from "../sim/state";

/** A dictionary entry and its parameters. The page resolves it, again after a change of language. */
export interface TextRef {
  key: MessageKey;
  params?: MessageParams;
}

/** One cell of the title card. */
export interface Stat {
  /** The HUD's name for the cell. */
  id: "term" | "leader" | "alive" | "majority";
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
  icon: "leader" | "candidate" | "countdown" | "down" | "ask" | "yes" | "no" | "beat";
  key: MessageKey;
}

export interface FeedLine {
  key: MessageKey;
  params: MessageParams;
  tone: "info" | "vote" | "good" | "bad";
}

/** What the page shows for one protocol. It holds dictionary keys, never resolved text. */
export interface ProtocolView {
  id: string;
  subtitleKey: MessageKey;
  /** The stat cells for a state. Their ids, order and labels are the same for every state. */
  stats(state: ClusterState): Stat[];
  legend: readonly LegendEntry[];
  /** The feed line of an event, or null for an event that writes none. */
  feed(e: SimEvent): FeedLine | null;
  scenarios: {
    splitVote: {
      offered: boolean;
      key: MessageKey;
      titleKey: MessageKey;
      /** Whether the scenario can run in this state. */
      canRun(state: ClusterState): boolean;
    };
  };
}
