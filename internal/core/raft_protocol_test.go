package core

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

func TestRaftDescribeMessageMatchesMessageEvent(t *testing.T) {
	describe := raft.Protocol().DescribeMessage
	msgs := []protocol.Message{
		{From: 0, To: 1, Type: raft.MsgRequestVote, Payload: raft.RequestVoteArgs{Term: 3, CandidateID: 0}},
		{From: 1, To: 0, Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{Term: 3, VoteGranted: true}},
		{From: 2, To: 0, Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{Term: 4}},
		{From: 0, To: 2, Type: raft.MsgAppendEntries, Payload: raft.AppendEntriesArgs{Term: 5, LeaderID: 0}},
		{From: 2, To: 0, Type: raft.MsgAppendEntriesReply, Payload: raft.AppendEntriesReply{Term: 5, Success: true}},
		{From: 1, To: 0, Type: raft.MsgAppendEntriesReply, Payload: raft.AppendEntriesReply{Term: 6}},
	}
	for _, msg := range msgs {
		e := messageEvent(msg)
		got := describe(msg)
		want := protocol.MessageInfo{Kind: e.Message, Term: e.Term, Granted: e.Granted}
		if got != want {
			t.Errorf("DescribeMessage(%+v) = %+v, messageEvent gives %+v", msg, got, want)
		}
	}
}

type discardNetworker struct{}

func (discardNetworker) Send(protocol.Message)        {}
func (discardNetworker) SendTo(protocol.Message, int) {}

type eventRecorder struct{ events []Event }

func (r *eventRecorder) OnEvent(e Event) { r.events = append(r.events, e) }

// memberNotifications runs outs through Member.apply for member id and returns the
// events it emits for notifications, leaving out the timer and stop events that the
// runtime emits for timer outputs and for stopping.
func memberNotifications(t *testing.T, id int, outs []raft.Output) []Event {
	t.Helper()
	mt := NewMockTimer(time.Unix(0, 0))
	rec := &eventRecorder{}
	m := newMember(context.Background(), id, mt, discardNetworker{}, NewMockNotifier(), rec, []int{0, 1, 2}, make(chan protocol.Message, 1), &sync.WaitGroup{})
	m.electionTimer = mt.NewTimer(time.Second)
	m.heartbeatTicker = mt.NewTicker(heartbeatInterval)
	m.quorumCheckTicker = mt.NewTicker(quorumCheckInterval)

	m.mu.Lock()
	m.apply(outs)
	m.mu.Unlock()

	var res []Event
	for _, e := range rec.events {
		switch e.Type {
		case EventElectionTimer, EventElectionTimerStopped, EventStopped:
			continue
		}
		res = append(res, e)
	}
	return res
}

// notifyEvents turns each Notify of outs into the Event it stands for.
func notifyEvents(id int, outs []protocol.Output) []Event {
	var res []Event
	for _, out := range outs {
		if n, ok := out.(protocol.Notify); ok {
			res = append(res, Event{
				Type: EventType(n.Event), Member: id,
				Peer: n.Peer, Term: n.Term, Votes: n.Votes, Failures: n.Failures, Contacted: n.Contacted,
			})
		}
	}
	return res
}

// TestRaftNotifyMatchesMemberEvents drives a legacy raft.Node and the adapter through
// the same events, and checks that each Notify of the adapter equals the event Member
// emits for the legacy output: the same core.EventType string and exactly the same
// fields.
func TestRaftNotifyMatchesMemberEvents(t *testing.T) {
	members := []int{0, 1, 2}
	legacy := map[int]*raft.Node{}
	adapter := map[int]protocol.Node{}
	for _, id := range members {
		legacy[id] = raft.NewNode(id, members)
		adapter[id] = raft.Protocol().NewNode(id, members)
	}
	timer := func(id int, name protocol.TimerName, legacyEvent func(*raft.Node) []raft.Output) ([]raft.Output, []protocol.Output) {
		return legacyEvent(legacy[id]), adapter[id].OnTimer(name)
	}
	message := func(msg protocol.Message) ([]raft.Output, []protocol.Output) {
		return legacy[msg.To].OnMessage(msg), adapter[msg.To].OnMessage(msg)
	}

	type step struct {
		name string
		id   int
		run  func() ([]raft.Output, []protocol.Output)
	}
	steps := []step{
		{"election timeout", 0, func() ([]raft.Output, []protocol.Output) {
			return timer(0, "election", (*raft.Node).OnElectionTimeout)
		}},
		{"vote request", 1, func() ([]raft.Output, []protocol.Output) {
			return message(protocol.Message{From: 0, To: 1, Type: raft.MsgRequestVote, Payload: raft.RequestVoteArgs{Term: 1, CandidateID: 0}})
		}},
		{"vote reply", 0, func() ([]raft.Output, []protocol.Output) {
			return message(protocol.Message{From: 1, To: 0, Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{Term: 1, VoteGranted: true}})
		}},
		{"quorum check", 0, func() ([]raft.Output, []protocol.Output) {
			return timer(0, "quorum-check", (*raft.Node).OnQuorumCheck)
		}},
	}
	for i := 0; i <= raft.MaxElectionFailures; i++ {
		steps = append(steps, step{"repeated election timeout", 2, func() ([]raft.Output, []protocol.Output) {
			return timer(2, "election", (*raft.Node).OnElectionTimeout)
		}})
	}

	seen := map[EventType]bool{}
	for _, s := range steps {
		legacyOuts, adapterOuts := s.run()
		want := memberNotifications(t, s.id, legacyOuts)
		got := notifyEvents(s.id, adapterOuts)
		if len(got) != len(want) {
			t.Fatalf("%s: adapter notifies %+v, Member emits %+v", s.name, got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Errorf("%s: Notify %d gives %+v, Member emits %+v", s.name, i, got[i], want[i])
			}
			seen[want[i].Type] = true
		}
	}

	for _, typ := range []EventType{EventBecameFollower, EventElectionStarted, EventVoteGranted, EventBecameLeader, EventLostQuorum, EventHalted} {
		if !seen[typ] {
			t.Errorf("no step covered %s", typ)
		}
	}
}
