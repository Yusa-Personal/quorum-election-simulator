package core

import (
	"context"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

func TestRaftDescribeMessageMatchesMessageEvent(t *testing.T) {
	describe := raft.Protocol().DescribeMessage
	tests := []struct {
		msg  protocol.Message
		want protocol.MessageInfo
	}{
		{
			protocol.Message{From: 0, To: 1, Type: raft.MsgRequestVote, Payload: raft.RequestVoteArgs{Term: 3, CandidateID: 0}},
			protocol.MessageInfo{Kind: raft.KindRequestVote, Term: 3},
		},
		{
			protocol.Message{From: 1, To: 0, Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{Term: 3, VoteGranted: true}},
			protocol.MessageInfo{Kind: raft.KindVoteReply, Term: 3, Granted: true},
		},
		{
			protocol.Message{From: 2, To: 0, Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{Term: 4}},
			protocol.MessageInfo{Kind: raft.KindVoteReply, Term: 4},
		},
		{
			protocol.Message{From: 0, To: 2, Type: raft.MsgAppendEntries, Payload: raft.AppendEntriesArgs{Term: 5, LeaderID: 0}},
			protocol.MessageInfo{Kind: raft.KindHeartbeat, Term: 5},
		},
		{
			protocol.Message{From: 2, To: 0, Type: raft.MsgAppendEntriesReply, Payload: raft.AppendEntriesReply{Term: 5, Success: true}},
			protocol.MessageInfo{Kind: raft.KindHeartbeatReply, Term: 5, Granted: true},
		},
		{
			protocol.Message{From: 1, To: 0, Type: raft.MsgAppendEntriesReply, Payload: raft.AppendEntriesReply{Term: 6}},
			protocol.MessageInfo{Kind: raft.KindHeartbeatReply, Term: 6},
		},
	}
	for _, tt := range tests {
		got := describe(tt.msg)
		if got != tt.want {
			t.Errorf("DescribeMessage(%+v) = %+v, want %+v", tt.msg, got, tt.want)
		}
		wantEvent := Event{
			Type: EventMessage, Member: tt.msg.From, Peer: tt.msg.To,
			Message: tt.want.Kind, Term: tt.want.Term, Granted: tt.want.Granted,
		}
		if e := messageEvent(tt.msg, got); e != wantEvent {
			t.Errorf("messageEvent(%+v) = %+v, want %+v", tt.msg, e, wantEvent)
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
func memberNotifications(t *testing.T, id int, outs []protocol.Output) []Event {
	t.Helper()
	mt := NewMockTimer(time.Unix(0, 0))
	rec := &eventRecorder{}
	m := newMember(context.Background(), id, mt, discardNetworker{}, NewMockNotifier(), rec, []int{0, 1, 2}, make(chan protocol.Message, 1), &sync.WaitGroup{})
	m.timers = newTimerTable(mt, raft.Protocol().Timers)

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

// TestRaftNotifyMatchesMemberEvents drives the Raft adapter through a run and checks the
// events that Member.apply emits for its outputs. The expected events are the ones Member
// emitted for the outputs of a bare raft.Node before the runtime ran on protocol.Node.
func TestRaftNotifyMatchesMemberEvents(t *testing.T) {
	members := []int{0, 1, 2}
	nodes := map[int]protocol.Node{}
	for _, id := range members {
		nodes[id] = raft.Protocol().NewNode(id, members)
	}
	timer := func(id int, name protocol.TimerName) func() []protocol.Output {
		return func() []protocol.Output { return nodes[id].OnTimer(name) }
	}
	message := func(msg protocol.Message) func() []protocol.Output {
		return func() []protocol.Output { return nodes[msg.To].OnMessage(msg) }
	}

	steps := []struct {
		name string
		id   int
		run  func() []protocol.Output
		want []Event
	}{
		{"election timeout", 0, timer(0, "election"), []Event{
			{Type: EventElectionStarted, Member: 0, Term: 1, Failures: 1},
		}},
		{"vote request", 1, message(protocol.Message{From: 0, To: 1, Type: raft.MsgRequestVote, Payload: raft.RequestVoteArgs{Term: 1, CandidateID: 0}}), []Event{
			{Type: EventBecameFollower, Member: 1, Term: 1},
			{Type: EventVoteGranted, Member: 1, Peer: 0, Term: 1},
		}},
		{"vote reply", 0, message(protocol.Message{From: 1, To: 0, Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{Term: 1, VoteGranted: true}}), []Event{
			{Type: EventBecameLeader, Member: 0, Term: 1, Votes: 2},
		}},
		{"quorum check", 0, timer(0, "quorum-check"), []Event{
			{Type: EventLostQuorum, Member: 0, Contacted: 1},
			{Type: EventBecameFollower, Member: 0, Term: 1},
		}},
		{"repeated election timeout 1", 2, timer(2, "election"), []Event{
			{Type: EventElectionStarted, Member: 2, Term: 1, Failures: 1},
		}},
		{"repeated election timeout 2", 2, timer(2, "election"), []Event{
			{Type: EventElectionStarted, Member: 2, Term: 2, Failures: 2},
		}},
		{"repeated election timeout 3", 2, timer(2, "election"), []Event{
			{Type: EventElectionStarted, Member: 2, Term: 3, Failures: 3},
		}},
		{"repeated election timeout 4", 2, timer(2, "election"), []Event{
			{Type: EventElectionStarted, Member: 2, Term: 4, Failures: 4},
		}},
		{"repeated election timeout 5", 2, timer(2, "election"), []Event{
			{Type: EventElectionStarted, Member: 2, Term: 5, Failures: 5},
		}},
		{"repeated election timeout 6", 2, timer(2, "election"), []Event{
			{Type: EventHalted, Member: 2, Failures: 6},
		}},
	}

	seen := map[EventType]bool{}
	for _, s := range steps {
		got := memberNotifications(t, s.id, s.run())
		if !reflect.DeepEqual(got, s.want) {
			t.Errorf("%s: Member emits %+v, want %+v", s.name, got, s.want)
		}
		for _, e := range got {
			seen[e.Type] = true
		}
	}

	for _, typ := range []EventType{EventBecameFollower, EventElectionStarted, EventVoteGranted, EventBecameLeader, EventLostQuorum, EventHalted} {
		if !seen[typ] {
			t.Errorf("no step covered %s", typ)
		}
	}
}
