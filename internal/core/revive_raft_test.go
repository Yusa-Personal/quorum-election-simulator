package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// The mock clock of these tests never moves: fireTimer plays each timer, so no member
// starts an election or sends a heartbeat on its own.

func requestVote(term, candidate, to int) protocol.Message {
	return protocol.Message{From: candidate, To: to, Type: raft.MsgRequestVote, Payload: raft.RequestVoteArgs{Term: term, CandidateID: candidate}}
}

// durableRaft is what Raft persists.
type durableRaft struct{ Term, VotedFor int }

func readDurable(t *testing.T, state []byte) durableRaft {
	t.Helper()
	var d durableRaft
	if err := json.Unmarshal(state, &d); err != nil {
		t.Errorf("durable state %q: %v", state, err)
	}
	return d
}

// askVote delivers a vote request to member id and returns the member's reply event.
func askVote(t *testing.T, q *Quorum, obs *recordingObserver, term, candidate, id int) Event {
	t.Helper()
	from := obs.len()
	q.members[id].Inbox <- requestVote(term, candidate, id)
	return obs.waitCount(t, from, 1, "vote reply", func(e Event) bool {
		return e.Type == EventMessage && e.Message == raft.KindVoteReply && e.Member == id && e.Peer == candidate
	})[0]
}

// reviveRaft revives member id and waits until it has started. It checks that the member's
// first events are revived, a status and the election timer, and that the status is that of
// a live Follower at term that knows no leader and has neither failures nor a halt.
func reviveRaft(t *testing.T, q *Quorum, obs *recordingObserver, id, term int) {
	t.Helper()
	want := Event{Type: EventStatus, Member: id, Role: raft.Follower.String(), Term: term, LeaderID: -1, Alive: true}
	from := obs.len()
	mustRevive(t, q, id)
	if got := q.Snapshot()[id]; got != want {
		t.Errorf("status right after the revive: %+v, want %+v", got, want)
	}
	got := obs.waitCount(t, from, 3, "events of the revived member", ofMember(id, EventRevived, EventStatus, EventElectionTimer))
	if got[0] != (Event{Type: EventRevived, Member: id}) || got[1] != want || got[2].Type != EventElectionTimer {
		t.Errorf("first events of the revived member: %+v, want revived, %+v and election_timer", got, want)
	}
}

// waitFollows waits until member id is a live Follower of leader at term.
func waitFollows(t *testing.T, q *Quorum, id, leader, term int) {
	t.Helper()
	want := Event{Type: EventStatus, Member: id, Role: raft.Follower.String(), Term: term, LeaderID: leader, Alive: true}
	deadline := time.Now().Add(5 * time.Second)
	for q.Snapshot()[id] != want {
		if time.Now().After(deadline) {
			t.Fatalf("status of member %d: %+v, want %+v", id, q.Snapshot()[id], want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestReviveRaftKeepsVote(t *testing.T) {
	const term = 5
	q, obs := startRun(t, 3)
	if e := askVote(t, q, obs, term, 0, 1); !e.Granted || e.Term != term {
		t.Fatalf("reply to candidate 0: %+v, want a vote in term %d", e, term)
	}
	// Twice, so that the state also outlives a revived member that persisted nothing.
	for i := 0; i < 2; i++ {
		q.KillMember(1)
		reviveRaft(t, q, obs, 1, term)
	}
	if e := askVote(t, q, obs, term, 2, 1); e.Granted || e.Term != term {
		t.Errorf("reply to candidate 2 after the revive: %+v, want a refusal in term %d", e, term)
	}
	if e := askVote(t, q, obs, term, 0, 1); !e.Granted || e.Term != term {
		t.Errorf("reply to candidate 0 after the revive: %+v, want the same vote in term %d", e, term)
	}
}

// A candidate's vote for itself is a vote too.
func TestReviveRaftCandidateKeepsOwnVote(t *testing.T) {
	q, obs := startRun(t, 3)
	fireTimer(q, 1, raft.TimerElection)
	q.KillMember(1)
	reviveRaft(t, q, obs, 1, 1)
	if e := askVote(t, q, obs, 1, 2, 1); e.Granted {
		t.Errorf("member 1 voted for itself and, after a revive, for member 2 in the same term: %+v", e)
	}
}

func TestReviveRaftWithoutDurableState(t *testing.T) {
	q, obs := startRun(t, 3)
	q.KillMember(1)
	if state := q.durable[1].load(); state != nil {
		t.Fatalf("durable state before the first Persist: %q, want nil", state)
	}
	reviveRaft(t, q, obs, 1, 0)
	if e := askVote(t, q, obs, 1, 2, 1); !e.Granted {
		t.Errorf("reply of the fresh member: %+v, want a vote", e)
	}
}

func TestReviveRaftLeaderRejoins(t *testing.T) {
	q, obs := startRun(t, 3)
	fireTimer(q, 0, raft.TimerElection)
	obs.waitCount(t, 0, 1, "became_leader in term 1", becameLeader(1))
	waitFollows(t, q, 1, 0, 1)
	waitFollows(t, q, 2, 0, 1)

	q.KillMember(0)
	fireTimer(q, 2, raft.TimerElection)
	obs.waitCount(t, 0, 1, "became_leader in term 2", becameLeader(2))
	waitFollows(t, q, 1, 2, 2)

	from := obs.len()
	reviveRaft(t, q, obs, 0, 1)
	fireTimer(q, 2, raft.TimerHeartbeat)
	waitFollows(t, q, 0, 2, 2)
	waitFollows(t, q, 1, 2, 2)
	if s := q.Snapshot()[2]; s.Role != raft.Leader.String() || s.Term != 2 || !s.Alive {
		t.Errorf("status of the new leader after the revive: %+v, want it to lead term 2", s)
	}
	if got := obs.matching(from, func(e Event) bool {
		return e.Type == EventElectionStarted || e.Type == EventBecameLeader || e.Type == EventLostQuorum
	}); len(got) != 0 {
		t.Errorf("the revive disturbed the cluster: %+v", got)
	}
}

func TestReviveRaftHaltedMember(t *testing.T) {
	q, obs := startRun(t, 5)
	for _, id := range []int{2, 3, 4} { // Two of five cannot elect a leader
		q.KillMember(id)
	}
	for i := 0; i <= raft.MaxElectionFailures; i++ {
		fireTimer(q, 1, raft.TimerElection)
	}
	obs.waitCount(t, 0, 1, "stopped", ofMember(1, EventStopped))
	if s := q.Snapshot()[1]; !s.Halted || s.Alive || s.Term != raft.MaxElectionFailures {
		t.Fatalf("status after the failed elections: %+v, want halted at term %d", s, raft.MaxElectionFailures)
	}

	reviveRaft(t, q, obs, 1, raft.MaxElectionFailures)
	from := obs.len()
	fireTimer(q, 1, raft.TimerElection)
	want := Event{Type: EventElectionStarted, Member: 1, Term: raft.MaxElectionFailures + 1, Failures: 1}
	if got := obs.matching(from, isEventType(EventElectionStarted)); !reflect.DeepEqual(got, []Event{want}) {
		t.Errorf("first election of the revived member: %+v, want %+v", got, want)
	}
}

// A protocol with RestoreNode is refused a revive in the same states as one without.
func TestReviveRaftRefused(t *testing.T) {
	refused := func(t *testing.T, q *Quorum, obs *recordingObserver, id int) {
		t.Helper()
		time.Sleep(50 * time.Millisecond) // Let what the set-up started finish
		from, before := obs.len(), q.Snapshot()
		if q.ReviveMember(id) {
			t.Fatalf("ReviveMember(%d) = true, want false", id)
		}
		time.Sleep(50 * time.Millisecond)
		if got := obs.since(from); len(got) != 0 {
			t.Errorf("events after a refused revive: %+v, want none", got)
		}
		if after := q.Snapshot(); !reflect.DeepEqual(after, before) {
			t.Errorf("a refused revive changed the statuses from %+v to %+v", before, after)
		}
	}
	t.Run("unknown ID", func(t *testing.T) {
		q, obs := startRun(t, 3)
		refused(t, q, obs, 3)
		refused(t, q, obs, -1)
	})
	t.Run("member is alive", func(t *testing.T) {
		q, obs := startRun(t, 3)
		refused(t, q, obs, 1)
	})
	t.Run("Start has not run", func(t *testing.T) {
		obs := &recordingObserver{}
		q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Observer: obs})
		t.Cleanup(q.Stop)
		q.KillMember(1)
		refused(t, q, obs, 1)
	})
	t.Run("no member is alive, the end not yet reported", func(t *testing.T) {
		q, obs := startRun(t, 3)
		q.internalWg.Add(1) // Hold the count above zero, so that the quorum cannot end yet
		defer q.internalWg.Done()
		for id := 0; id < 3; id++ {
			q.KillMember(id)
		}
		refused(t, q, obs, 1)
	})
	t.Run("the quorum has ended", func(t *testing.T) {
		q, obs := startRun(t, 3)
		for id := 0; id < 3; id++ {
			q.KillMember(id)
		}
		obs.waitCount(t, 0, 1, "quorum_ended", isEventType(EventQuorumEnded))
		refused(t, q, obs, 1)
	})
	t.Run("the quorum was stopped", func(t *testing.T) {
		q, obs := startRun(t, 3)
		q.Stop()
		obs.waitCount(t, 0, 1, "quorum_ended", isEventType(EventQuorumEnded))
		refused(t, q, obs, 1)
	})
}

// A failed restore leaves the inbox and the count of running members as they were.
func TestReviveRestoreErrorChangesNothing(t *testing.T) {
	proto := raft.Protocol()
	proto.RestoreNode = func(int, []int, []byte) (protocol.Node, error) { return nil, errors.New("bad state") }
	obs := &recordingObserver{}
	q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Observer: obs, Protocol: proto})
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, 3, "initial election_timer", isEventType(EventElectionTimer))

	q.KillMember(1)
	old := q.members[1]
	<-old.done
	old.Inbox <- requestVote(1, 0, 1)
	if q.ReviveMember(1) {
		t.Fatal("ReviveMember(1) = true although RestoreNode failed")
	}
	if q.members[1] != old || old.IsAlive() || len(old.Inbox) != 1 {
		t.Errorf("a failed restore changed member 1: replaced %v, alive %v, %d messages in its inbox, want 1",
			q.members[1] != old, old.IsAlive(), len(old.Inbox))
	}
	q.KillMember(0)
	q.KillMember(2)
	waitForChannelReceive(t, q.Done(), 5*time.Second, "quorum Done after a failed restore")
	if got := obs.matching(0, isEventType(EventRevived)); len(got) != 0 {
		t.Errorf("revived events: %+v, want none", got)
	}
}

// durableCheck is a Networker that compares each message that asks for or grants a vote
// with what the sender has recorded by then.
type durableCheck struct {
	t    *testing.T
	slot *durableSlot
	seen map[protocol.MessageType]int
}

func (n *durableCheck) Send(protocol.Message) {}

func (n *durableCheck) SendTo(msg protocol.Message, _ int) {
	var want durableRaft
	switch p := msg.Payload.(type) {
	case raft.RequestVoteArgs:
		want = durableRaft{p.Term, msg.From}
	case raft.RequestVoteReply:
		if !p.VoteGranted {
			return
		}
		want = durableRaft{p.Term, msg.To}
	default:
		return
	}
	n.seen[msg.Type]++
	if got := readDurable(n.t, n.slot.load()); got != want {
		n.t.Errorf("durable state when %s is sent: %+v, want %+v", msg.Type, got, want)
	}
}

func TestPersistBeforeSend(t *testing.T) {
	proto, mt := raft.Protocol(), NewMockTimer(time.Unix(0, 0))
	slot := &durableSlot{}
	net := &durableCheck{t: t, slot: slot, seen: map[protocol.MessageType]int{}}
	m := newProtocolMember(context.Background(), proto, proto.NewNode(0, []int{0, 1, 2}), slot, 0, mt, net, NewMockNotifier(), nil, make(chan protocol.Message, 1), &sync.WaitGroup{})
	m.timers = newTimerTable(mt, proto.Timers)

	for term := 1; term < 8; term += 2 {
		m.handle(func() []protocol.Output { return m.node.OnTimer(raft.TimerElection) })
		m.handle(func() []protocol.Output { return m.node.OnMessage(requestVote(term+1, 2, 0)) })
	}
	want := map[protocol.MessageType]int{raft.MsgRequestVote: 8, raft.MsgRequestVoteReply: 4}
	if !reflect.DeepEqual(net.seen, want) {
		t.Errorf("messages checked: %v, want %v", net.seen, want)
	}
}

func TestDurableSlotCopies(t *testing.T) {
	slot, state := &durableSlot{}, []byte("state")
	slot.save(state)
	state[0] = 'X'
	slot.load()[1] = 'X'
	if got := slot.load(); !bytes.Equal(got, []byte("state")) {
		t.Errorf("the slot holds %q after its caller changed the slices it passed and got, want %q", got, "state")
	}
}

// Under the stress no member votes for two candidates in a term, whatever was killed and
// revived in between, and no term has two leaders.
func TestReviveConcurrentRaft(t *testing.T) {
	obs := stressRevive(t, raft.Protocol())
	type memberTerm struct{ member, term int }
	votes, leaders := map[memberTerm]int{}, map[int]int{}
	for _, e := range obs.since(0) {
		switch e.Type {
		case EventElectionStarted, EventVoteGranted:
			candidate := e.Peer
			if e.Type == EventElectionStarted {
				candidate = e.Member
			}
			key := memberTerm{e.Member, e.Term}
			if before, ok := votes[key]; ok && before != candidate {
				t.Errorf("member %d voted for %d and %d in term %d", e.Member, before, candidate, e.Term)
			}
			votes[key] = candidate
		case EventBecameLeader:
			if before, ok := leaders[e.Term]; ok && before != e.Member {
				t.Errorf("members %d and %d both led term %d", before, e.Member, e.Term)
			}
			leaders[e.Term] = e.Member
		}
	}
	if len(votes) == 0 {
		t.Error("no member voted")
	}
}
