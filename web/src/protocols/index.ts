import { raft } from "./raft";
import type { ProtocolView } from "./types";

const VIEWS: readonly ProtocolView[] = [raft];

/** The view of the protocol with this id; Raft's without an id or for an unknown one. */
export function protocolView(id?: string): ProtocolView {
  return VIEWS.find((view) => view.id === id) ?? raft;
}
