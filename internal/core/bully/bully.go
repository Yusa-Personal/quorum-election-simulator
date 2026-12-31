package bully

import (
	"fmt"
	"sort"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// Bully's timer names.
const (
	TimerLeaderTimeout   protocol.TimerName = "leader-timeout"
	TimerAnswerWait      protocol.TimerName = "answer-wait"
	TimerCoordinatorWait protocol.TimerName = "coordinator-wait"
	TimerHeartbeat       protocol.TimerName = "heartbeat"
)

// Timer durations in milliseconds; the package doc explains them.
const (
	LeaderTimeoutMinMs = 1500
	LeaderTimeoutMaxMs = 3000
	AnswerWaitMs       = 800
	CoordinatorWaitMs  = 1500
	HeartbeatMs        = 500
)

// Message types. Bully's messages carry no payload.
const (
	MsgElection    protocol.MessageType = "Election"
	MsgAnswer      protocol.MessageType = "Answer"
	MsgCoordinator protocol.MessageType = "Coordinator"
	MsgHeartbeat   protocol.MessageType = "Heartbeat"
)

// Message kinds that DescribeMessage reports, one per message type.
const (
	KindElection    = "election"
	KindAnswer      = "answer"
	KindCoordinator = "coordinator"
	KindHeartbeat   = "heartbeat"
)

// Roles, as the strings of Status.Role. They equal Raft's role strings.
const (
	RoleFollower  = "Follower"
	RoleCandidate = "Candidate"
	RoleLeader    = "Leader"
)

// Notify events. They equal the strings of the matching core.EventType constants.
const (
	eventBecameFollower  = "became_follower"
	eventElectionStarted = "election_started"
	eventBecameLeader    = "became_leader"
)

// Protocol describes Bully to the runtime.
func Protocol() *protocol.Protocol {
	return &protocol.Protocol{
		Name: "bully",
		Timers: []protocol.TimerSpec{
			{Name: TimerLeaderTimeout, MinMs: LeaderTimeoutMinMs, MaxMs: LeaderTimeoutMaxMs, Countdown: true},
			{Name: TimerAnswerWait, MinMs: AnswerWaitMs, MaxMs: AnswerWaitMs},
			{Name: TimerCoordinatorWait, MinMs: CoordinatorWaitMs, MaxMs: CoordinatorWaitMs},
			{Name: TimerHeartbeat, MinMs: HeartbeatMs, MaxMs: HeartbeatMs, Periodic: true},
		},
		Roles:        []string{RoleFollower, RoleCandidate, RoleLeader},
		MessageKinds: []string{KindElection, KindAnswer, KindCoordinator, KindHeartbeat},
		Events:       []string{eventBecameFollower, eventElectionStarted, eventBecameLeader},
		NewNode: func(id int, members []int) protocol.Node {
			return NewNode(id, members)
		},
		DescribeMessage: describeMessage,
		FreshRevive:     true, // A node has nothing to remember: it learns the coordinator again
	}
}

// phase is where an electing member is in its election.
type phase int

const (
	awaitingAnswer      phase = iota // election sent to higher IDs; answer-wait armed
	awaitingCoordinator              // an answer arrived; coordinator-wait armed
)

// Node is one member's Bully state. It has no goroutines, timers or I/O.
type Node struct {
	id      int
	members []int // every member, this one included, ascending
	role    string
	leader  int
	phase   phase
}

// NewNode returns a follower that knows no coordinator.
func NewNode(id int, members []int) *Node {
	ms := append([]int(nil), members...)
	sort.Ints(ms)
	return &Node{id: id, members: ms, role: RoleFollower, leader: -1}
}

// Start arms leader-timeout.
func (n *Node) Start() []protocol.Output {
	return []protocol.Output{protocol.SetTimer{Name: TimerLeaderTimeout}}
}

// Status returns a copy of the member's state.
func (n *Node) Status() protocol.Status {
	return protocol.Status{ID: n.id, Role: n.role, LeaderID: n.leader}
}

// OnTimer handles the named timer firing.
func (n *Node) OnTimer(name protocol.TimerName) []protocol.Output {
	switch name {
	case TimerLeaderTimeout:
		if n.role == RoleLeader || n.role == RoleCandidate {
			return nil
		}
		return n.startElection()
	case TimerAnswerWait:
		if n.role == RoleCandidate && n.phase == awaitingAnswer {
			return n.becomeCoordinator()
		}
	case TimerCoordinatorWait:
		if n.role == RoleCandidate && n.phase == awaitingCoordinator {
			return n.startElection()
		}
	case TimerHeartbeat:
		if n.role == RoleLeader {
			return n.toOthers(MsgHeartbeat)
		}
	}
	return nil
}

// OnMessage handles one delivered message.
func (n *Node) OnMessage(msg protocol.Message) []protocol.Output {
	if msg.From == n.id {
		return nil
	}
	switch msg.Type {
	case MsgElection:
		if msg.From > n.id {
			return nil
		}
		outs := []protocol.Output{n.send(msg.From, MsgAnswer)}
		switch n.role {
		case RoleLeader:
			outs = append(outs, n.send(msg.From, MsgCoordinator))
		case RoleFollower:
			outs = append(outs, n.startElection()...)
		}
		return outs
	case MsgAnswer:
		if n.role == RoleCandidate && n.phase == awaitingAnswer && msg.From > n.id {
			n.phase = awaitingCoordinator
			return []protocol.Output{
				protocol.CancelTimer{Name: TimerAnswerWait},
				protocol.SetTimer{Name: TimerCoordinatorWait},
			}
		}
	case MsgCoordinator, MsgHeartbeat:
		if msg.From < n.id {
			// A lower member claims to coordinate: bully it.
			if n.role == RoleCandidate {
				return nil
			}
			return n.startElection()
		}
		if n.role == RoleFollower && n.leader == msg.From {
			return []protocol.Output{protocol.SetTimer{Name: TimerLeaderTimeout}}
		}
		return n.becomeFollower(msg.From)
	}
	return nil
}

// startElection sends election to every higher ID, or makes this member coordinator
// when there is none.
func (n *Node) startElection() []protocol.Output {
	wasLeader := n.role == RoleLeader
	n.role = RoleCandidate
	n.leader = -1
	n.phase = awaitingAnswer
	outs := []protocol.Output{
		protocol.CancelTimer{Name: TimerLeaderTimeout},
		protocol.CancelTimer{Name: TimerCoordinatorWait},
	}
	if wasLeader {
		outs = append(outs, protocol.CancelTimer{Name: TimerHeartbeat})
	}
	outs = append(outs, protocol.Notify{
		Event: eventElectionStarted,
		Log:   fmt.Sprintf("Member %d: Starting a Bully election", n.id),
	})
	var higher []protocol.Output
	for _, m := range n.members {
		if m > n.id {
			higher = append(higher, n.send(m, MsgElection))
		}
	}
	if len(higher) == 0 {
		return append(outs, n.becomeCoordinator()...)
	}
	outs = append(outs, higher...)
	return append(outs, protocol.SetTimer{Name: TimerAnswerWait})
}

// becomeCoordinator makes this member the coordinator and announces it to all.
func (n *Node) becomeCoordinator() []protocol.Output {
	n.role = RoleLeader
	n.leader = n.id
	outs := []protocol.Output{
		protocol.CancelTimer{Name: TimerAnswerWait},
		protocol.CancelTimer{Name: TimerCoordinatorWait},
		protocol.CancelTimer{Name: TimerLeaderTimeout},
		protocol.Notify{
			Event: eventBecameLeader,
			Log:   fmt.Sprintf("Member %d: Became coordinator", n.id),
		},
	}
	outs = append(outs, n.toOthers(MsgCoordinator)...)
	return append(outs, protocol.SetTimer{Name: TimerHeartbeat})
}

// becomeFollower makes this member follow the coordinator leader.
func (n *Node) becomeFollower(leader int) []protocol.Output {
	var outs []protocol.Output
	switch n.role {
	case RoleLeader:
		outs = append(outs, protocol.CancelTimer{Name: TimerHeartbeat})
	case RoleCandidate:
		outs = append(outs,
			protocol.CancelTimer{Name: TimerAnswerWait},
			protocol.CancelTimer{Name: TimerCoordinatorWait},
		)
	}
	changed := n.role != RoleFollower
	n.role = RoleFollower
	n.leader = leader
	if changed {
		outs = append(outs, protocol.Notify{
			Event: eventBecameFollower,
			Log:   fmt.Sprintf("Member %d: Following coordinator %d", n.id, leader),
		})
	}
	return append(outs, protocol.SetTimer{Name: TimerLeaderTimeout})
}

func (n *Node) send(to int, typ protocol.MessageType) protocol.Output {
	return protocol.Send{Msg: protocol.Message{From: n.id, To: to, Type: typ}}
}

// toOthers sends a message of type typ to every other member, in ascending ID order.
func (n *Node) toOthers(typ protocol.MessageType) []protocol.Output {
	var outs []protocol.Output
	for _, m := range n.members {
		if m != n.id {
			outs = append(outs, n.send(m, typ))
		}
	}
	return outs
}

// describeMessage gives each message type its own kind; an unknown type gives the zero
// MessageInfo. Bully has no terms and no granted flag.
func describeMessage(msg protocol.Message) protocol.MessageInfo {
	switch msg.Type {
	case MsgElection:
		return protocol.MessageInfo{Kind: KindElection}
	case MsgAnswer:
		return protocol.MessageInfo{Kind: KindAnswer}
	case MsgCoordinator:
		return protocol.MessageInfo{Kind: KindCoordinator}
	case MsgHeartbeat:
		return protocol.MessageInfo{Kind: KindHeartbeat}
	}
	return protocol.MessageInfo{}
}
