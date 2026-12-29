package core

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/bully"
)

// startBully starts a Bully quorum of n members on a MockTimer.
func startBully(t *testing.T, n int) (*Quorum, *recordingObserver, *MockTimer) {
	t.Helper()
	mockTimer := NewMockTimer(time.Now())
	obs := &recordingObserver{}
	q := NewQuorumWithOptions(n, mockTimer, Options{Notifier: NewMockNotifier(), Observer: obs, Protocol: bully.Protocol()})
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, n, "election_timer", isEventType(EventElectionTimer)) // Every member has started
	return q, obs, mockTimer
}

// advanceUntilLeader advances the mock clock until member leader has the Leader role,
// every other live member is a Follower that names it, and exactly the members of live
// are alive.
func advanceUntilLeader(t *testing.T, q *Quorum, mockTimer *MockTimer, leader int, live ...int) {
	t.Helper()
	settled := func() bool {
		for _, s := range q.Snapshot() {
			if s.Alive != slices.Contains(live, s.Member) {
				t.Fatalf("member %d: alive = %v, want live members %v", s.Member, s.Alive, live)
			}
			role := bully.RoleFollower
			if s.Member == leader {
				role = bully.RoleLeader
			}
			if s.Alive && (s.Role != role || s.LeaderID != leader) {
				return false
			}
		}
		return true
	}
	for i := 0; i < 300; i++ { // 30 s of simulated time
		if settled() {
			return
		}
		mockTimer.AdvanceTime(100 * time.Millisecond)
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("members %v did not settle on leader %d: %+v", live, leader, q.Snapshot())
}

func TestBullyHighestLiveMemberLeads(t *testing.T) {
	q, obs, mockTimer := startBully(t, 5)
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)

	q.KillMember(4)
	advanceUntilLeader(t, q, mockTimer, 3, 0, 1, 2, 3)

	q.KillMember(3)
	advanceUntilLeader(t, q, mockTimer, 2, 0, 1, 2)

	for _, id := range []int{4, 3, 2} {
		if got := obs.matching(0, func(e Event) bool { return e.Type == EventBecameLeader && e.Member == id }); len(got) == 0 {
			t.Errorf("no became_leader event from member %d", id)
		}
	}
}

// Bully needs no majority: the last member leads until it is killed too.
func TestBullyLastMemberLeads(t *testing.T) {
	q, obs, mockTimer := startBully(t, 5)
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)
	for id := 4; id > 0; id-- {
		q.KillMember(id)
	}
	advanceUntilLeader(t, q, mockTimer, 0, 0)

	for i := 0; i < 100; i++ { // 10 s of simulated time
		mockTimer.AdvanceTime(100 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
	advanceUntilLeader(t, q, mockTimer, 0, 0)
	if got := obs.matching(0, isEventType(EventQuorumEnded)); len(got) != 0 {
		t.Fatalf("quorum_ended while member 0 is alive: %+v", got)
	}

	q.KillMember(0)
	obs.waitCount(t, 0, 1, "quorum_ended", isEventType(EventQuorumEnded))
	waitForChannelReceive(t, q.Done(), time.Second, "quorum Done after the last member was killed")
	if got := obs.matching(0, isEventType(EventHalted)); len(got) != 0 {
		t.Errorf("halted events: %+v, want none", got)
	}
}

func TestBullyHasNoSplitVote(t *testing.T) {
	q, obs, mockTimer := startBully(t, 5)
	check := func(when string) {
		t.Helper()
		time.Sleep(50 * time.Millisecond) // Let messages in flight arrive; mock time stands still
		from, before := obs.len(), q.Snapshot()
		if q.SplitVote() {
			t.Errorf("%s: SplitVote() = true, want false", when)
		}
		time.Sleep(50 * time.Millisecond)
		if got := obs.since(from); len(got) != 0 {
			t.Errorf("%s: events after SplitVote: %+v, want none", when, got)
		}
		if after := q.Snapshot(); !slices.Equal(after, before) {
			t.Errorf("%s: SplitVote changed the statuses from %+v to %+v", when, before, after)
		}
	}
	check("before the first election")
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)
	check("with a leader")
}

func TestBullyStartLine(t *testing.T) {
	lines := logLines(t)
	startBully(t, 3)
	for id := 0; id < 3; id++ {
		checkLines(t, id, lines(id), []string{fmt.Sprintf("info: Member %d: Started Bully Node", id)})
	}
}
