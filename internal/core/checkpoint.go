package core

import (
	"errors"
	"fmt"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// CheckpointVersion is the format version that Quorum.Checkpoint writes and
// ValidateCheckpoint accepts.
const CheckpointVersion = 1

// maxCheckpointMembers bounds the cluster that NewQuorumFromCheckpoint creates, so that a
// malformed member count is an error and not an attempt to allocate that many members. A
// caller with a lower limit checks it with ValidateCheckpoint.
const maxCheckpointMembers = 1024

// Checkpoint is the durable state of a whole cluster in a form that survives the process.
// States holds the opaque bytes each member last persisted, by member ID (0 to Members-1);
// a member with no entry, or an empty one, starts fresh.
type Checkpoint struct {
	Version  int            `json:"version"`
	Protocol string         `json:"protocol"`
	Members  int            `json:"members"`
	States   map[int][]byte `json:"states"`
}

// ValidateCheckpoint returns an error unless a cluster of proto can be restored from cp: the
// version and the protocol match, the member count is within [minMembers, maxMembers], and
// every state belongs to a member and is accepted by proto.RestoreNode.
func ValidateCheckpoint(proto *protocol.Protocol, cp Checkpoint, minMembers, maxMembers int) error {
	if cp.Version != CheckpointVersion {
		return fmt.Errorf("checkpoint: version %d is not supported, want %d", cp.Version, CheckpointVersion)
	}
	if proto == nil {
		return errors.New("checkpoint: no protocol to restore")
	}
	if proto.RestoreNode == nil {
		return errNoDurableState(proto)
	}
	if cp.Protocol != proto.Name {
		return fmt.Errorf("checkpoint: made by protocol %q, want %q", cp.Protocol, proto.Name)
	}
	// Before anything is allocated for the members
	if cp.Members < minMembers || cp.Members > maxMembers {
		return fmt.Errorf("checkpoint: %d members, want %d to %d", cp.Members, minMembers, maxMembers)
	}
	for id := range cp.States {
		if id < 0 || id >= cp.Members {
			return fmt.Errorf("checkpoint: state of unknown member %d in a cluster of %d", id, cp.Members)
		}
	}
	ids := memberIDs(cp.Members)
	for _, id := range ids {
		if _, err := proto.RestoreNode(id, ids, cp.States[id]); err != nil {
			return fmt.Errorf("checkpoint: member %d: %w", id, err)
		}
	}
	return nil
}

// NewQuorumFromCheckpoint creates a quorum whose members start from the states in cp, as
// NewQuorumWithOptions creates a fresh one. It returns an error when cp is not valid for
// opts.Protocol (Raft when nil). It keeps no reference to cp.
func NewQuorumFromCheckpoint(cp Checkpoint, timer Timer, opts Options) (*Quorum, error) {
	proto := opts.Protocol
	if proto == nil {
		proto = defaultProtocol()
	}
	if err := ValidateCheckpoint(proto, cp, 1, maxCheckpointMembers); err != nil {
		return nil, err
	}
	return newQuorum(cp.Members, timer, opts, cp.States, proto.RestoreNode)
}

// Checkpoint returns a copy of what every member has persisted so far; a member that
// persisted nothing has no entry. It returns an error when the protocol cannot restore a
// member. It takes only the lock of each durable slot, so it never waits for a member that
// is handling an event or for Stop.
func (q *Quorum) Checkpoint() (Checkpoint, error) {
	if q.proto.RestoreNode == nil {
		return Checkpoint{}, errNoDurableState(q.proto)
	}
	cp := Checkpoint{
		Version:  CheckpointVersion,
		Protocol: q.proto.Name,
		Members:  q.size,
		States:   make(map[int][]byte, q.size),
	}
	for id, slot := range q.durable {
		if state := slot.load(); len(state) > 0 {
			cp.States[id] = state
		}
	}
	return cp, nil
}

func errNoDurableState(proto *protocol.Protocol) error {
	return fmt.Errorf("checkpoint: protocol %q keeps no durable state", proto.Name)
}
