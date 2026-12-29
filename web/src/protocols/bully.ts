// Mirror Roles and MessageKinds of bully.Protocol in internal/core/bully/bully.go. The
// contract test in internal/core reads both lists from this file as written.
export const ROLES = ["Follower", "Candidate", "Leader"];
export const MESSAGE_KINDS = ["election", "answer", "coordinator", "heartbeat"];
