// Package bully is the Bully election algorithm as a protocol.Node: crash-stop, with no
// quorum, where the highest live ID becomes coordinator. It imports only
// internal/protocol and is not registered with the runtime yet.
//
// A member that suspects the coordinator sends election to every higher ID. A higher
// member that is alive replies answer and runs its own election; a coordinator
// replies answer and announces itself to the sender with coordinator. A member that
// gets no answer within answer-wait becomes coordinator: it sends coordinator to all
// and then a heartbeat every 500 ms. A member that got an answer waits
// coordinator-wait for the coordinator message and starts over if none comes. A
// coordinator or heartbeat from a lower ID makes a higher member that is not already
// electing start an election.
//
// # Timers
//
//   - leader-timeout, 1500–3000 ms drawn by the runtime, is the Countdown timer.
//     A heartbeat or coordinator message from the coordinator resets it; when it
//     expires, a member that is not coordinator starts an election.
//   - answer-wait is fixed at 800 ms. It must outlast a round trip, election out
//     and answer back, or a live higher member would be taken for dead. The
//     visualizer's one-way latency is at most 260 ms (internal/sim/session.go),
//     so a round trip is at most 520 ms; 800 ms leaves margin for handling.
//   - coordinator-wait is fixed at 1500 ms. The highest live member received the
//     same election message, so it either was already electing or started its
//     own election when the message arrived. It becomes coordinator when its
//     answer-wait ends, 800 ms later, and its coordinator message takes at most
//     260 ms more: about 1060 ms after it received the election. The waiting
//     member arms coordinator-wait only when an answer has arrived, at least one
//     one-way latency after that, so 1500 ms leaves room for the whole chain.
//   - heartbeat is fixed at 500 ms and periodic; only the coordinator sets it.
//
// # Status
//
// Roles reuse Raft's strings: Follower, Candidate while electing, and Leader for the
// coordinator. Term is always 0, Halted is never true, and LeaderID is -1 until a
// coordinator is known and while electing.
package bully
