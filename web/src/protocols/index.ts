import { bully } from "./bully";
import { neutralView } from "./neutral";
import { raft } from "./raft";
import type { ProtocolView } from "./types";

const VIEWS: readonly ProtocolView[] = [raft, bully];

/** The view made for the protocol with this id, if there is one. */
export function ownView(id: string | null | undefined): ProtocolView | undefined {
  return VIEWS.find((view) => view.id === id);
}

/** The view to show for a protocol id: its own or the neutral one, and Raft's without an id. */
export function protocolView(id?: string): ProtocolView {
  return id ? (ownView(id) ?? neutralView(id)) : raft;
}
