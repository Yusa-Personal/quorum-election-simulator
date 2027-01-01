package raft

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// Raft's timer names.
const (
	TimerElection    protocol.TimerName = "election"
	TimerHeartbeat   protocol.TimerName = "heartbeat"
	TimerQuorumCheck protocol.TimerName = "quorum-check"
)

// Message kinds that DescribeMessage reports, one per message type.
const (
	KindRequestVote    = "request_vote"
	KindVoteReply      = "vote_reply"
	KindHeartbeat      = "heartbeat"
	KindHeartbeatReply = "heartbeat_reply"
)

// Notify events. They equal the strings of the matching core.EventType constants.
const (
	eventBecameFollower  = "became_follower"
	eventElectionStarted = "election_started"
	eventVoteGranted     = "vote_granted"
	eventBecameLeader    = "became_leader"
	eventLostQuorum      = "lost_quorum"
	eventHalted          = "halted"
)

// Protocol describes Raft to the runtime. Its nodes adapt Node to protocol.Node.
func Protocol() *protocol.Protocol {
	return &protocol.Protocol{
		Name: "raft",
		Timers: []protocol.TimerSpec{
			{Name: TimerElection, MinMs: 1500, MaxMs: 3000, Countdown: true},
			{Name: TimerHeartbeat, MinMs: 500, MaxMs: 500, Periodic: true},
			{Name: TimerQuorumCheck, MinMs: 2000, MaxMs: 2000, Periodic: true},
		},
		Roles:        []string{Follower.String(), Candidate.String(), Leader.String()},
		MessageKinds: []string{KindRequestVote, KindVoteReply, KindHeartbeat, KindHeartbeatReply},
		Events: []string{
			eventBecameFollower, eventElectionStarted, eventVoteGranted,
			eventBecameLeader, eventLostQuorum, eventHalted,
		},
		NewNode: func(id int, members []int) protocol.Node {
			return &protocolNode{node: NewNode(id, members)}
		},
		RestoreNode: restoreNode, DescribeMessage: describeMessage,
		Scenarios: map[string]protocol.Scenario{"split-vote": splitVote},
	}
}

func restoreNode(id int, members []int, state []byte) (protocol.Node, error) {
	n := NewNode(id, members)
	if len(state) > 0 {
		var s struct {
			Term     *int `json:"term"`
			VotedFor *int `json:"votedFor"`
		}
		if err := json.Unmarshal(state, &s); err != nil {
			return nil, fmt.Errorf("raft: decode durable state: %w", err)
		}
		if s.Term == nil || s.VotedFor == nil || *s.Term < 0 {
			return nil, fmt.Errorf("raft: missing vote or invalid term")
		}
		v := *s.VotedFor
		if v != noVote && v != id && !slices.Contains(members, v) {
			return nil, fmt.Errorf("raft: invalid vote %d", v)
		}
		n.term, n.votedFor = *s.Term, v
	}
	return &protocolNode{node: n}, nil
}

// splitVote makes two members time out together, so both become candidates for the same
// term. It picks two eligible members (not halted, not leader, below MaxElectionFailures)
// that share a term, the highest such term, and fires the election timer of the lower ID,
// then of the higher ID. It returns no firings when no such pair exists.
func splitVote(statuses []protocol.Status, intn func(int) int) ([]protocol.Firing, string) {
	byTerm := make(map[int][]int)
	for _, s := range statuses {
		if s.Halted || s.Role == Leader.String() || s.Failures >= MaxElectionFailures {
			continue
		}
		byTerm[s.Term] = append(byTerm[s.Term], s.ID)
	}
	term := -1
	for t, ids := range byTerm {
		if len(ids) >= 2 && t > term {
			term = t
		}
	}
	if term < 0 {
		return nil, ""
	}

	// IDs were appended in ascending order, so a < b keeps the lower ID first.
	pool := byTerm[term]
	a := intn(len(pool))
	b := intn(len(pool) - 1)
	if b >= a {
		b++
	}
	if a > b {
		a, b = b, a
	}
	return []protocol.Firing{
		{Member: pool[a], Timer: TimerElection},
		{Member: pool[b], Timer: TimerElection},
	}, fmt.Sprintf("Split vote: members %d and %d time out together at term %d", pool[a], pool[b], term)
}

// protocolNode adapts Node to protocol.Node.
type protocolNode struct {
	node *Node
}

func (p *protocolNode) Start() []protocol.Output {
	return []protocol.Output{protocol.SetTimer{Name: TimerElection}}
}

func (p *protocolNode) OnMessage(msg protocol.Message) []protocol.Output {
	return translate(p.node.id, p.node.OnMessage(msg))
}

func (p *protocolNode) OnTimer(name protocol.TimerName) []protocol.Output {
	switch name {
	case TimerElection:
		return translate(p.node.id, p.node.OnElectionTimeout())
	case TimerHeartbeat:
		return translate(p.node.id, p.node.OnHeartbeatTick())
	case TimerQuorumCheck:
		return translate(p.node.id, p.node.OnQuorumCheck())
	}
	return nil
}

func (p *protocolNode) Status() protocol.Status {
	s := p.node.Status()
	return protocol.Status{
		ID:       s.ID,
		Role:     s.Role.String(),
		Term:     s.Term,
		LeaderID: s.LeaderID,
		Failures: s.ElectionFailures,
		Halted:   s.Halted,
	}
}

// translate turns the outputs of member id into protocol outputs, in order.
func translate(id int, outs []Output) []protocol.Output {
	if outs == nil {
		return nil
	}
	res := make([]protocol.Output, 0, len(outs))
	for _, out := range outs {
		switch o := out.(type) {
		case Persist:
			res = append(res, protocol.Persist{State: o.State})
		case Send:
			res = append(res, protocol.Send{Msg: o.Msg})
		case ResetElectionTimer:
			res = append(res, protocol.SetTimer{Name: TimerElection})
		case StopElectionTimer:
			res = append(res, protocol.CancelTimer{Name: TimerElection})
		case StartHeartbeats:
			res = append(res, protocol.SetTimer{Name: TimerQuorumCheck}, protocol.SetTimer{Name: TimerHeartbeat})
		case StopHeartbeats:
			res = append(res, protocol.CancelTimer{Name: TimerHeartbeat}, protocol.CancelTimer{Name: TimerQuorumCheck})
		case BecameFollower:
			res = append(res, protocol.Notify{
				Event: eventBecameFollower, Term: o.Term,
				Log: fmt.Sprintf("Member %d: Becoming Follower for term %d", id, o.Term),
			})
		case StartedElection:
			res = append(res, protocol.Notify{
				Event: eventElectionStarted, Term: o.Term, Failures: o.Failures,
				Log: fmt.Sprintf("Member %d: Starting election for term %d (Failures: %d)", id, o.Term, o.Failures),
			})
		case VoteGranted:
			res = append(res, protocol.Notify{
				Event: eventVoteGranted, Peer: o.Candidate, Term: o.Term,
				Log: fmt.Sprintf("Member %d: Voted for %d in term %d", id, o.Candidate, o.Term),
			})
		case BecameLeader:
			res = append(res, protocol.Notify{
				Event: eventBecameLeader, Term: o.Term, Votes: o.Votes,
				Log: fmt.Sprintf("Member %d: Won election for term %d with %d votes", id, o.Term, o.Votes),
			})
		case LostQuorum:
			res = append(res, protocol.Notify{
				Event: eventLostQuorum, Contacted: o.Contacted,
				Log:   fmt.Sprintf("Member %d: Lost quorum (contacted %d peers). Stepping down.", id, o.Contacted),
				Level: protocol.Warn,
			})
		case Halted:
			res = append(res, protocol.Notify{
				Event: eventHalted, Failures: o.Failures,
				Log:   fmt.Sprintf("Member %d: Exceeded max election failures (%d). Stopping.", id, MaxElectionFailures),
				Level: protocol.Error,
			}, protocol.Halt{})
		}
	}
	return res
}

// describeMessage gives each message type its own kind. A payload it does not know gives
// the zero MessageInfo.
func describeMessage(msg protocol.Message) protocol.MessageInfo {
	switch p := msg.Payload.(type) {
	case RequestVoteArgs:
		return protocol.MessageInfo{Kind: KindRequestVote, Term: p.Term}
	case RequestVoteReply:
		return protocol.MessageInfo{Kind: KindVoteReply, Term: p.Term, Granted: p.VoteGranted}
	case AppendEntriesArgs:
		return protocol.MessageInfo{Kind: KindHeartbeat, Term: p.Term}
	case AppendEntriesReply:
		return protocol.MessageInfo{Kind: KindHeartbeatReply, Term: p.Term, Granted: p.Success}
	}
	return protocol.MessageInfo{}
}
