package core

import (
	"errors"
	"math/rand"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/bully"
	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// loneNode stands in for a protocol that allows a revive and whose members halt by
// themselves: a "Halt" message or a fire of its timer halts the member, and every message
// is reported with its sender. It sends nothing.
type loneNode struct {
	id  int
	got int
}

func (n *loneNode) Start() []protocol.Output {
	return []protocol.Output{protocol.SetTimer{Name: "tick"}}
}

func (n *loneNode) OnTimer(protocol.TimerName) []protocol.Output {
	return []protocol.Output{protocol.Halt{}}
}

func (n *loneNode) OnMessage(m protocol.Message) []protocol.Output {
	n.got++ // Changes the status, so that one follows each message
	outs := []protocol.Output{protocol.Notify{Event: "got", Peer: m.From, Log: "got"}}
	if m.Type == "Halt" {
		outs = append(outs, protocol.Halt{})
	}
	return outs
}

func (n *loneNode) Status() protocol.Status {
	return protocol.Status{ID: n.id, Role: "Lone", Term: n.got}
}

func loneProtocol() *protocol.Protocol {
	return &protocol.Protocol{
		Name:            "lone",
		Timers:          []protocol.TimerSpec{{Name: "tick", MinMs: 100, MaxMs: 200}},
		NewNode:         func(id int, _ []int) protocol.Node { return &loneNode{id: id} },
		DescribeMessage: func(protocol.Message) protocol.MessageInfo { return protocol.MessageInfo{} },
		FreshRevive:     true,
	}
}

// startLone starts n loneNodes and waits until every member has started.
func startLone(t *testing.T, n int) (*Quorum, *recordingObserver, *MockTimer) {
	t.Helper()
	mockTimer := NewMockTimer(time.Now())
	obs := &recordingObserver{}
	q := NewQuorumWithOptions(n, mockTimer, Options{Observer: obs, Protocol: loneProtocol()})
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, n, "initial status", isEventType(EventStatus))
	return q, obs, mockTimer
}

func ofMember(id int, types ...EventType) func(Event) bool {
	return func(e Event) bool {
		for _, typ := range types {
			if e.Type == typ && e.Member == id {
				return true
			}
		}
		return false
	}
}

func mustRevive(t *testing.T, q *Quorum, id int) {
	t.Helper()
	if !q.ReviveMember(id) {
		t.Fatalf("ReviveMember(%d) = false, want true", id)
	}
}

func TestFreshReviveByProtocol(t *testing.T) {
	if !bully.Protocol().FreshRevive {
		t.Error("Bully: FreshRevive = false, want true")
	}
	if raft.Protocol().FreshRevive {
		t.Error("Raft: FreshRevive = true, want false: a member that forgot its vote could vote twice in a term")
	}
}

func TestReviveHighestBullyMemberTakesOver(t *testing.T) {
	q, _, mockTimer := startBully(t, 5)
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)
	q.KillMember(4)
	advanceUntilLeader(t, q, mockTimer, 3, 0, 1, 2, 3)

	mustRevive(t, q, 4)
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)
}

func TestReviveLowerBullyMemberKeepsLeader(t *testing.T) {
	q, obs, mockTimer := startBully(t, 5)
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)
	q.KillMember(1)
	advanceUntilLeader(t, q, mockTimer, 4, 0, 2, 3, 4)

	from := obs.len()
	mustRevive(t, q, 1)
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)
	for i := 0; i < 50; i++ { // 5 s of simulated time, longer than any leader timeout
		mockTimer.AdvanceTime(100 * time.Millisecond)
		time.Sleep(5 * time.Millisecond)
	}
	advanceUntilLeader(t, q, mockTimer, 4, 0, 1, 2, 3, 4)
	for _, s := range obs.matching(from, ofMember(4, EventStatus)) {
		if s.Role != bully.RoleLeader {
			t.Errorf("member 4 stopped leading after the revive of member 1: %+v", s)
		}
	}
}

// startWith starts three members of proto and waits until every member has started.
func startWith(t *testing.T, proto *protocol.Protocol) (*Quorum, *recordingObserver) {
	t.Helper()
	obs := &recordingObserver{}
	q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Observer: obs, Protocol: proto})
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, 3, "initial status", isEventType(EventStatus))
	return q, obs
}

func TestReviveRefused(t *testing.T) {
	bullyQuorum := func(t *testing.T) (*Quorum, *recordingObserver) {
		q, obs, _ := startBully(t, 3)
		return q, obs
	}
	unstarted := func(t *testing.T) (*Quorum, *recordingObserver) {
		obs := &recordingObserver{}
		q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Observer: obs, Protocol: bully.Protocol()})
		t.Cleanup(q.Stop)
		return q, obs
	}
	// A stand-in protocol with neither FreshRevive nor RestoreNode.
	noRevive := func(t *testing.T) (*Quorum, *recordingObserver) {
		proto := loneProtocol()
		proto.FreshRevive = false
		return startWith(t, proto)
	}
	restoreFails := func(t *testing.T) (*Quorum, *recordingObserver) {
		proto := loneProtocol()
		proto.RestoreNode = func(int, []int, []byte) (protocol.Node, error) { return nil, errors.New("bad state") }
		return startWith(t, proto)
	}
	cases := []struct {
		name  string
		start func(t *testing.T) (*Quorum, *recordingObserver)
		setUp func(t *testing.T, q *Quorum, obs *recordingObserver)
		id    int
	}{
		{"FreshRevive is false and RestoreNode is nil", noRevive,
			func(_ *testing.T, q *Quorum, _ *recordingObserver) { q.KillMember(1) }, 1},
		{"RestoreNode returns an error", restoreFails,
			func(_ *testing.T, q *Quorum, _ *recordingObserver) { q.KillMember(1) }, 1},
		{"unknown ID", bullyQuorum, nil, 3},
		{"negative ID", bullyQuorum, nil, -1},
		{"member is alive", bullyQuorum, nil, 1},
		{"Start has not run", unstarted,
			func(_ *testing.T, q *Quorum, _ *recordingObserver) { q.KillMember(1) }, 1},
		{"no member is alive, the end not yet reported", bullyQuorum, func(_ *testing.T, q *Quorum, _ *recordingObserver) {
			// Hold the count above zero, so that the quorum cannot end yet.
			q.internalWg.Add(1)
			for id := 0; id < 3; id++ {
				q.KillMember(id)
			}
		}, 1},
		{"the quorum has ended", bullyQuorum, func(t *testing.T, q *Quorum, obs *recordingObserver) {
			for id := 0; id < 3; id++ {
				q.KillMember(id)
			}
			obs.waitCount(t, 0, 1, "quorum_ended", isEventType(EventQuorumEnded))
		}, 1},
		{"the quorum was stopped", bullyQuorum, func(t *testing.T, q *Quorum, obs *recordingObserver) {
			q.Stop()
			obs.waitCount(t, 0, 1, "quorum_ended", isEventType(EventQuorumEnded))
		}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			q, obs := c.start(t)
			if c.setUp != nil {
				c.setUp(t, q, obs)
			}
			if c.name == "no member is alive, the end not yet reported" {
				defer q.internalWg.Done()
			}
			time.Sleep(50 * time.Millisecond) // Let what the set-up started finish
			from, before, member := obs.len(), q.Snapshot(), q.members[c.id]
			if q.ReviveMember(c.id) {
				t.Fatalf("ReviveMember(%d) = true, want false", c.id)
			}
			time.Sleep(50 * time.Millisecond)
			if got := obs.since(from); len(got) != 0 {
				t.Errorf("events after a refused revive: %+v, want none", got)
			}
			if after := q.Snapshot(); !reflect.DeepEqual(after, before) {
				t.Errorf("a refused revive changed the statuses from %+v to %+v", before, after)
			}
			if q.members[c.id] != member {
				t.Error("a refused revive replaced the member")
			}
		})
	}
}

// The events of the revived member, after a kill and after a member halted by itself. The
// slow observer keeps the old goroutine busy with its last event when the revive arrives.
func TestReviveEventOrder(t *testing.T) {
	stops := map[string]func(q *Quorum){
		"killed": func(q *Quorum) { q.KillMember(1) },
		"halted": func(q *Quorum) { q.members[1].Inbox <- protocol.Message{From: 0, To: 1, Type: "Halt"} },
	}
	for name, stop := range stops {
		t.Run(name, func(t *testing.T) {
			rec := &recordingObserver{}
			slow := ObserverFunc(func(e Event) {
				if e.Type == EventStatus && !e.Alive {
					time.Sleep(50 * time.Millisecond)
				}
				rec.OnEvent(e)
			})
			q := NewQuorumWithOptions(2, NewMockTimer(time.Now()), Options{Observer: slow, Protocol: loneProtocol()})
			q.Start()
			t.Cleanup(q.Stop)
			rec.waitCount(t, 0, 2, "initial status", isEventType(EventStatus))

			stop(q)
			rec.waitCount(t, 0, 1, "stopped", ofMember(1, EventStopped))
			from := rec.len()
			mustRevive(t, q, 1)
			rec.waitCount(t, from, 1, "live status of the revived member", func(e Event) bool {
				return e.Type == EventStatus && e.Member == 1 && e.Alive
			})
			time.Sleep(100 * time.Millisecond) // Longer than the old goroutine could still be busy

			got := rec.matching(0, func(e Event) bool { return e.Type != EventQuorumStarted && e.Member == 1 })
			at := -1
			for i, e := range got {
				if e.Type == EventRevived {
					if at >= 0 {
						t.Fatalf("more than one revived event: %+v", got)
					}
					at = i
				}
			}
			if at < 0 || !reflect.DeepEqual(got[at], Event{Type: EventRevived, Member: 1}) {
				t.Fatalf("events of member 1: %+v, want one revived that carries only the ID", got)
			}
			stopped := false
			for _, e := range got[:at] {
				stopped = stopped || e.Type == EventStopped
			}
			if !stopped {
				t.Errorf("no stopped event before revived: %+v", got)
			}
			// A fresh node: its first status is the initial one.
			if want := []Event{{Type: EventStatus, Member: 1, Role: "Lone", Alive: true}}; !reflect.DeepEqual(got[at+1:], want) {
				t.Errorf("events after revived: %+v, want %+v", got[at+1:], want)
			}
		})
	}
}

// The revived member handles none of the messages that reached its inbox while it was
// stopped, and those that arrive later.
func TestReviveDiscardsOldMessages(t *testing.T) {
	q, obs, _ := startLone(t, 2)
	q.KillMember(1)
	<-q.members[1].done // Nobody reads the inbox from here on
	inbox := q.members[1].Inbox
	for i := 0; i < 45; i++ {
		inbox <- protocol.Message{From: 100 + i, To: 1, Type: "Old"}
	}

	from := obs.len()
	mustRevive(t, q, 1)
	inbox <- protocol.Message{From: 0, To: 1, Type: "New"}
	obs.waitCount(t, from, 1, "the new message", func(e Event) bool { return e.Type == "got" && e.Peer == 0 })
	if got := obs.matching(from, isEventType("got")); len(got) != 1 {
		t.Errorf("the revived member handled %d messages, want only the new one: %+v", len(got), got)
	}
}

func TestReviveQuorumEndsWithLastMember(t *testing.T) {
	q, obs, _ := startLone(t, 3)
	q.KillMember(2)
	mustRevive(t, q, 2)
	q.KillMember(0)
	q.KillMember(1)
	time.Sleep(50 * time.Millisecond)
	if got := obs.matching(0, isEventType(EventQuorumEnded)); len(got) != 0 {
		t.Fatalf("quorum_ended while the revived member is alive: %+v", got)
	}
	select {
	case <-q.Done():
		t.Fatal("the quorum is done while the revived member is alive")
	default:
	}

	mustRevive(t, q, 0) // The revived member 2 is the only live one
	q.KillMember(2)
	q.KillMember(0)
	waitForChannelReceive(t, q.Done(), time.Second, "quorum Done after every member stopped")
	time.Sleep(50 * time.Millisecond)
	if got := obs.matching(0, isEventType(EventQuorumEnded)); !reflect.DeepEqual(got, []Event{{Type: EventQuorumEnded, Members: 3}}) {
		t.Errorf("quorum_ended events: %+v, want one with 3 members", got)
	}
}

// stressRevive runs revive, kill, Snapshot and Size from several goroutines that
// begin before Start, then stops the quorum while they still run. It checks that nothing
// deadlocks, that some revive worked, and the events: for each member stopped and revived
// alternate, and the quorum ends once. It returns the events.
func stressRevive(t *testing.T, proto *protocol.Protocol) *recordingObserver {
	t.Helper()
	const members = 5
	mockTimer := NewMockTimer(time.Now())
	obs := &recordingObserver{}
	q := NewQuorumWithOptions(members, mockTimer, Options{Observer: obs, Protocol: proto})

	quit := make(chan struct{})
	var wg sync.WaitGroup
	run := func(pause time.Duration, f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-quit:
					return
				default:
					f()
					time.Sleep(pause)
				}
			}
		}()
	}
	for i := 0; i < 3; i++ {
		run(200*time.Microsecond, func() { q.ReviveMember(rand.Intn(members)) })
	}
	run(time.Millisecond, func() { q.KillMember(1 + rand.Intn(members-1)) })
	run(time.Millisecond, func() { q.Snapshot() })
	run(time.Millisecond, func() {
		if n := q.Size(); n != members {
			t.Errorf("Size() = %d, want %d", n, members)
		}
	})
	run(time.Millisecond, func() { mockTimer.AdvanceTime(20 * time.Millisecond) })

	finished := make(chan struct{})
	go func() {
		defer close(finished)
		time.Sleep(5 * time.Millisecond)
		q.Start()
		time.Sleep(300 * time.Millisecond)
		q.Stop()
		time.Sleep(5 * time.Millisecond) // The commands also arrive after Stop
		close(quit)
		wg.Wait()
	}()
	select {
	case <-finished:
	case <-time.After(20 * time.Second):
		t.Fatal("concurrent revive, kill, Snapshot, Size and Stop did not finish: deadlock")
	}

	waitForChannelReceive(t, q.Done(), time.Second, "quorum Done after Stop")
	obs.waitCount(t, 0, 1, "quorum_ended", isEventType(EventQuorumEnded))
	if n := len(obs.matching(0, isEventType(EventRevived))); n == 0 {
		t.Error("no member was revived")
	}
	for id := 0; id < members; id++ {
		down := false
		for _, e := range obs.matching(0, ofMember(id, EventStopped, EventRevived)) {
			if e.Type == EventRevived && !down {
				t.Errorf("member %d: revived without a stopped before it", id)
			}
			down = e.Type == EventStopped
		}
		if !down {
			t.Errorf("member %d: no stopped after the last revive", id)
		}
	}
	for _, s := range q.Snapshot() {
		if s.Alive {
			t.Errorf("member %d is alive after Stop", s.Member)
		}
	}
	return obs
}

func TestReviveConcurrentBully(t *testing.T) {
	stressRevive(t, bully.Protocol())
}

// Here members also halt by themselves, without the quorum's lock, so the last live one can
// go at any moment of a revive. The quorum may then end before Stop.
func TestReviveConcurrentWithHalts(t *testing.T) {
	stressRevive(t, loneProtocol())
	// Two members that halt within moments of each other, against a revive: whether it
	// succeeds or not, the quorum ends once, after the last member.
	for i := 0; i < 200; i++ {
		obs := &recordingObserver{}
		q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Observer: obs, Protocol: loneProtocol()})
		q.Start()
		q.KillMember(2)
		inboxes := []chan protocol.Message{q.members[0].Inbox, q.members[1].Inbox}
		var wg sync.WaitGroup
		for _, inbox := range inboxes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				inbox <- protocol.Message{Type: "Halt"}
			}()
		}
		revived := q.ReviveMember(2)
		wg.Wait()
		if revived {
			time.Sleep(100 * time.Microsecond)
			if got := obs.matching(0, isEventType(EventQuorumEnded)); len(got) != 0 {
				t.Fatalf("round %d: quorum_ended while the revived member is alive", i)
			}
			q.KillMember(2)
		}
		waitForChannelReceive(t, q.Done(), 5*time.Second, "quorum Done after every member halted")
		q.Stop()
		if n := len(obs.matching(0, isEventType(EventQuorumEnded))); n != 1 {
			t.Fatalf("round %d: %d quorum_ended events, want 1", i, n)
		}
	}
}
