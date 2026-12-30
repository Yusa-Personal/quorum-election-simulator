/** The looks a packet can have, named for what is drawn; `neutral` is a message of unknown meaning. */
export const PACKET_STYLES = ["letter", "heart", "crown", "pebble", "dot", "small-dot", "neutral"] as const;

export type PacketStyle = (typeof PACKET_STYLES)[number];

/** The style with this id, or the neutral one, so that every message is drawn. */
export function packetStyle(id: string): PacketStyle {
  return PACKET_STYLES.find((style) => style === id) ?? "neutral";
}
