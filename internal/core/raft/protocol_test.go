package raft

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

func TestProtocolDescription(t *testing.T) {
	p := Protocol()
	if p.Name != "raft" {
		t.Errorf("Name = %q, want raft", p.Name)
	}
	want := []protocol.TimerSpec{
		{Name: "election", MinMs: 1500, MaxMs: 3000, Countdown: true},
		{Name: "heartbeat", MinMs: 500, MaxMs: 500, Periodic: true},
		{Name: "quorum-check", MinMs: 2000, MaxMs: 2000, Periodic: true},
	}
	if !reflect.DeepEqual(p.Timers, want) {
		t.Errorf("Timers = %+v, want %+v", p.Timers, want)
	}
	if p.NewNode == nil || p.DescribeMessage == nil {
		t.Fatal("NewNode and DescribeMessage must be set")
	}
}

func TestProtocolStatusIsComparable(t *testing.T) {
	a := Protocol().NewNode(1, members(3)).Status()
	b := Protocol().NewNode(1, members(3)).Status()
	if a != b {
		t.Errorf("equal statuses compare unequal: %+v, %+v", a, b)
	}
}

func TestProtocolStart(t *testing.T) {
	got := Protocol().NewNode(0, members(3)).Start()
	want := []protocol.Output{protocol.SetTimer{Name: "election"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Start() = %#v, want %#v", got, want)
	}
}

func TestProtocolStatus(t *testing.T) {
	n := Protocol().NewNode(0, members(3))
	n.OnTimer("election")
	n.OnMessage(voteReply(1, 0, 1, true))
	want := protocol.Status{ID: 0, Role: "Leader", Term: 1, LeaderID: 0, Failures: 0, Halted: false}
	if got := n.Status(); got != want {
		t.Errorf("Status() = %+v, want %+v", got, want)
	}
}

// TestTranslate checks each legacy output against its protocol outputs and their order.
func TestTranslate(t *testing.T) {
	msg := requestVote(3, 4, 2)
	tests := []struct {
		name string
		in   Output
		want []protocol.Output
	}{
		{"Send", Send{Msg: msg}, []protocol.Output{protocol.Send{Msg: msg}}},
		{"ResetElectionTimer", ResetElectionTimer{}, []protocol.Output{protocol.SetTimer{Name: "election"}}},
		{"StopElectionTimer", StopElectionTimer{}, []protocol.Output{protocol.CancelTimer{Name: "election"}}},
		{"StartHeartbeats", StartHeartbeats{}, []protocol.Output{
			protocol.SetTimer{Name: "quorum-check"}, protocol.SetTimer{Name: "heartbeat"},
		}},
		{"StopHeartbeats", StopHeartbeats{}, []protocol.Output{
			protocol.CancelTimer{Name: "heartbeat"}, protocol.CancelTimer{Name: "quorum-check"},
		}},
		{"BecameFollower", BecameFollower{Term: 4}, []protocol.Output{protocol.Notify{
			Event: "became_follower", Term: 4,
			Log: "Member 7: Becoming Follower for term 4", Level: protocol.Info,
		}}},
		{"StartedElection", StartedElection{Term: 3, Failures: 2}, []protocol.Output{protocol.Notify{
			Event: "election_started", Term: 3, Failures: 2,
			Log: "Member 7: Starting election for term 3 (Failures: 2)", Level: protocol.Info,
		}}},
		{"VoteGranted", VoteGranted{Candidate: 2, Term: 5}, []protocol.Output{protocol.Notify{
			Event: "vote_granted", Peer: 2, Term: 5,
			Log: "Member 7: Voted for 2 in term 5", Level: protocol.Info,
		}}},
		{"BecameLeader", BecameLeader{Term: 6, Votes: 3}, []protocol.Output{protocol.Notify{
			Event: "became_leader", Term: 6, Votes: 3,
			Log: "Member 7: Won election for term 6 with 3 votes", Level: protocol.Info,
		}}},
		{"LostQuorum", LostQuorum{Contacted: 1}, []protocol.Output{protocol.Notify{
			Event: "lost_quorum", Contacted: 1,
			Log: "Member 7: Lost quorum (contacted 1 peers). Stepping down.", Level: protocol.Warn,
		}}},
		{"Halted", Halted{Failures: 6}, []protocol.Output{
			protocol.Notify{
				Event: "halted", Failures: 6,
				Log:   fmt.Sprintf("Member 7: Exceeded max election failures (%d). Stopping.", MaxElectionFailures),
				Level: protocol.Error,
			},
			protocol.Halt{},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := translate(7, []Output{tt.in}); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("translate(%#v) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}

	// A sequence keeps its order.
	got := translate(7, []Output{StopHeartbeats{}, ResetElectionTimer{}})
	want := []protocol.Output{
		protocol.CancelTimer{Name: "heartbeat"}, protocol.CancelTimer{Name: "quorum-check"},
		protocol.SetTimer{Name: "election"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("sequence: got %#v, want %#v", got, want)
	}
	if got := translate(7, nil); got != nil {
		t.Errorf("translate(nil) = %#v, want nil", got)
	}
}

// TestOnTimer checks that each timer name dispatches to the matching legacy method, by
// driving a legacy Node and an adapter through the same events.
func TestOnTimer(t *testing.T) {
	// leaderPair returns node 0 of a 3-node cluster as leader of term 1, as a legacy
	// Node and as an adapter.
	leaderPair := func() (*Node, protocol.Node) {
		legacy := NewNode(0, members(3))
		adapter := Protocol().NewNode(0, members(3))
		legacy.OnElectionTimeout()
		adapter.OnTimer("election")
		legacy.OnMessage(voteReply(1, 0, 1, true))
		adapter.OnMessage(voteReply(1, 0, 1, true))
		return legacy, adapter
	}

	t.Run("election", func(t *testing.T) {
		legacy := NewNode(0, members(3))
		adapter := Protocol().NewNode(0, members(3))
		want := translate(0, legacy.OnElectionTimeout())
		got := adapter.OnTimer("election")
		if len(got) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("OnTimer(election) = %#v, want %#v", got, want)
		}
	})
	t.Run("heartbeat", func(t *testing.T) {
		legacy, adapter := leaderPair()
		want := translate(0, legacy.OnHeartbeatTick())
		got := adapter.OnTimer("heartbeat")
		if len(got) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("OnTimer(heartbeat) = %#v, want %#v", got, want)
		}
	})
	t.Run("quorum-check", func(t *testing.T) {
		legacy, adapter := leaderPair()
		want := translate(0, legacy.OnQuorumCheck())
		got := adapter.OnTimer("quorum-check")
		if len(got) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("OnTimer(quorum-check) = %#v, want %#v", got, want)
		}
		if adapter.Status() != (protocol.Status{ID: 0, Role: "Follower", Term: 1, LeaderID: -1}) {
			t.Errorf("Status() after lost quorum = %+v", adapter.Status())
		}
	})
	t.Run("unknown", func(t *testing.T) {
		_, adapter := leaderPair()
		if got := adapter.OnTimer("no-such-timer"); got != nil {
			t.Errorf("OnTimer(unknown) = %#v, want nil", got)
		}
	})
}

func TestProtocolOnMessage(t *testing.T) {
	legacy := NewNode(1, members(3))
	adapter := Protocol().NewNode(1, members(3))
	msg := requestVote(0, 1, 1)
	want := translate(1, legacy.OnMessage(msg))
	got := adapter.OnMessage(msg)
	if len(got) == 0 || !reflect.DeepEqual(got, want) {
		t.Errorf("OnMessage = %#v, want %#v", got, want)
	}
}

func TestDescribeMessage(t *testing.T) {
	describe := Protocol().DescribeMessage
	tests := []struct {
		msg  Message
		want protocol.MessageInfo
	}{
		{requestVote(0, 1, 3), protocol.MessageInfo{Kind: "request_vote", Term: 3}},
		{voteReply(1, 0, 3, true), protocol.MessageInfo{Kind: "vote_reply", Term: 3, Granted: true}},
		{voteReply(1, 0, 4, false), protocol.MessageInfo{Kind: "vote_reply", Term: 4}},
		{appendEntries(0, 1, 2), protocol.MessageInfo{Kind: "heartbeat", Term: 2}},
		{appendEntriesReply(1, 0, 2), protocol.MessageInfo{Kind: "heartbeat_reply", Term: 2, Granted: true}},
		{Message{From: 1, To: 0, Type: MsgAppendEntriesReply, Payload: AppendEntriesReply{Term: 5}}, protocol.MessageInfo{Kind: "heartbeat_reply", Term: 5}},
		{Message{From: 1, To: 0, Type: "Other", Payload: "x"}, protocol.MessageInfo{}},
	}
	for _, tt := range tests {
		if got := describe(tt.msg); got != tt.want {
			t.Errorf("DescribeMessage(%+v) = %+v, want %+v", tt.msg, got, tt.want)
		}
	}
}

func TestSplitVoteScenario(t *testing.T) {
	follower := func(id, term int) protocol.Status {
		return protocol.Status{ID: id, Role: "Follower", Term: term, LeaderID: -1}
	}
	with := func(s protocol.Status, change func(*protocol.Status)) protocol.Status {
		change(&s)
		return s
	}
	pair := func(a, b int) []protocol.Firing {
		return []protocol.Firing{{Member: a, Timer: "election"}, {Member: b, Timer: "election"}}
	}
	tests := []struct {
		name     string
		statuses []protocol.Status
		draws    []int // What intn returns, in order
		want     []protocol.Firing
		wantLog  string
	}{
		{"no members", nil, nil, nil, ""},
		{"one member", []protocol.Status{follower(0, 1)}, nil, nil, ""},
		{"no shared term", []protocol.Status{follower(0, 1), follower(1, 2)}, nil, nil, ""},
		{"first two", []protocol.Status{follower(0, 0), follower(1, 0), follower(2, 0)}, []int{0, 0},
			pair(0, 1), "Split vote: members 0 and 1 time out together at term 0"},
		{"lower ID first", []protocol.Status{follower(0, 0), follower(1, 0), follower(2, 0)}, []int{2, 0},
			pair(0, 2), "Split vote: members 0 and 2 time out together at term 0"},
		{"highest shared term", []protocol.Status{follower(0, 1), follower(1, 1), follower(3, 4), follower(5, 4), follower(6, 7)}, []int{1, 0},
			pair(3, 5), "Split vote: members 3 and 5 time out together at term 4"},
		{"a candidate is eligible", []protocol.Status{
			with(follower(0, 1), func(s *protocol.Status) { s.Role = "Candidate" }), follower(1, 1),
		}, []int{0, 0}, pair(0, 1), "Split vote: members 0 and 1 time out together at term 1"},
		{"leader left out", []protocol.Status{
			with(follower(0, 1), func(s *protocol.Status) { s.Role = "Leader" }), follower(1, 1),
		}, nil, nil, ""},
		{"halted left out", []protocol.Status{
			with(follower(0, 1), func(s *protocol.Status) { s.Halted = true }), follower(1, 1),
		}, nil, nil, ""},
		{"failure limit reached", []protocol.Status{
			with(follower(0, 1), func(s *protocol.Status) { s.Failures = MaxElectionFailures }), follower(1, 1),
		}, nil, nil, ""},
		{"one below the failure limit", []protocol.Status{
			with(follower(0, 1), func(s *protocol.Status) { s.Failures = MaxElectionFailures - 1 }), follower(1, 1),
		}, []int{0, 0}, pair(0, 1), "Split vote: members 0 and 1 time out together at term 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			draws := tt.draws
			intn := func(n int) int {
				if len(draws) == 0 {
					t.Fatalf("unexpected intn(%d)", n)
				}
				d := draws[0]
				draws = draws[1:]
				if d >= n {
					t.Fatalf("intn(%d), but the test draws %d", n, d)
				}
				return d
			}
			got, line := Protocol().Scenarios["split-vote"](tt.statuses, intn)
			if !reflect.DeepEqual(got, tt.want) || line != tt.wantLog {
				t.Errorf("split-vote = %+v, %q; want %+v, %q", got, line, tt.want, tt.wantLog)
			}
			if len(draws) != 0 {
				t.Errorf("draws left over: %v", draws)
			}
		})
	}
}
