package core

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// newTimedMember returns member 0 of three with its timer table built on a MockTimer,
// as Run builds it, but with no event loop: the test plays the loop's part.
func newTimedMember(t *testing.T) (*Member, *MockTimer) {
	t.Helper()
	mt := NewMockTimer(time.Unix(0, 0))
	m := newMember(context.Background(), 0, mt, discardNetworker{}, NewMockNotifier(), &recordingObserver{}, []int{0, 1, 2}, make(chan protocol.Message, 10), &sync.WaitGroup{})
	m.timers = newTimerTable(mt, raft.Protocol().Timers)
	m.started = true
	return m, mt
}

// received takes the value waiting in the named timer's channel, as the event loop
// would, and reports whether there was one.
func received(m *Member, name protocol.TimerName) (time.Time, bool) {
	select {
	case v := <-m.timers[m.timerIndex(name)].c():
		return v, true
	default:
		return time.Time{}, false
	}
}

func TestFirstEventsAreStatusThenElectionTimer(t *testing.T) {
	obs := &recordingObserver{}
	q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Observer: obs})
	q.Start()
	defer q.Stop()

	firstTwo := func() map[int][]Event {
		obs.mu.Lock()
		defer obs.mu.Unlock()
		res := map[int][]Event{}
		for _, e := range obs.events {
			if e.Type == EventQuorumStarted || e.Type == EventMessage {
				continue
			}
			if len(res[e.Member]) < 2 {
				res[e.Member] = append(res[e.Member], e)
			}
		}
		return res
	}
	deadline := time.Now().Add(2 * time.Second)
	var got map[int][]Event
	for {
		got = firstTwo()
		if (len(got[0]) == 2 && len(got[1]) == 2 && len(got[2]) == 2) || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	for id := 0; id < 3; id++ {
		evs := got[id]
		if len(evs) != 2 || evs[0].Type != EventStatus || evs[1].Type != EventElectionTimer {
			t.Fatalf("member %d: first events %+v, want status then election_timer", id, evs)
		}
		if d := evs[1].DurationMs; d < 1500 || d >= 3000 {
			t.Errorf("member %d: initial election_timer %d ms, want [1500, 3000)", id, d)
		}
	}
}

func TestReplacedOrCancelledTimerNeverReachesNode(t *testing.T) {
	election := raft.TimerElection

	t.Run("fire received before the reset", func(t *testing.T) {
		m, mt := newTimedMember(t)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.setTimerLocked(election)
		mt.AdvanceTime(3 * time.Second) // past the old deadline
		v, ok := received(m, election)
		if !ok {
			t.Fatal("the election timer did not fire")
		}
		m.setTimerLocked(election)
		if m.fireLocked(m.timerIndex(election), v) {
			t.Fatal("a fire of the replaced timer reached the node")
		}
		if term := m.node.Status().Term; term != 0 {
			t.Fatalf("term %d after a stale fire, want 0", term)
		}

		// The new arming still fires and reaches the node.
		mt.AdvanceTime(3 * time.Second)
		v, ok = received(m, election)
		if !ok {
			t.Fatal("the replaced election timer did not fire")
		}
		if !m.fireLocked(m.timerIndex(election), v) {
			t.Fatal("the fire of the current timer did not reach the node")
		}
		if term := m.node.Status().Term; term != 1 {
			t.Fatalf("term %d after the election timeout, want 1", term)
		}
		if m.fireLocked(m.timerIndex(election), v) {
			t.Fatal("a one-shot fire reached the node twice")
		}
	})

	t.Run("fire left in the channel at the reset", func(t *testing.T) {
		m, mt := newTimedMember(t)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.setTimerLocked(election)
		mt.AdvanceTime(3 * time.Second)
		m.setTimerLocked(election)
		if v, ok := received(m, election); ok {
			t.Fatalf("a fire stamped %v of the replaced timer is still in the channel", v)
		}
	})

	t.Run("fire received before the cancel", func(t *testing.T) {
		m, mt := newTimedMember(t)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.setTimerLocked(election)
		mt.AdvanceTime(3 * time.Second)
		v, ok := received(m, election)
		if !ok {
			t.Fatal("the election timer did not fire")
		}
		m.cancelTimerLocked(election)
		if m.fireLocked(m.timerIndex(election), v) {
			t.Fatal("a fire of the cancelled timer reached the node")
		}
		if term := m.node.Status().Term; term != 0 {
			t.Fatalf("term %d after a stale fire, want 0", term)
		}
	})

	t.Run("fire left in the channel at the cancel", func(t *testing.T) {
		m, mt := newTimedMember(t)
		m.mu.Lock()
		defer m.mu.Unlock()
		m.setTimerLocked(election)
		mt.AdvanceTime(3 * time.Second)
		m.cancelTimerLocked(election)
		if v, ok := received(m, election); ok {
			t.Fatalf("a fire stamped %v of the cancelled timer is still in the channel", v)
		}
	})

	t.Run("periodic timer replaced after its deadline", func(t *testing.T) {
		m, mt := newTimedMember(t)
		m.mu.Lock()
		defer m.mu.Unlock()
		hb := raft.TimerHeartbeat
		m.setTimerLocked(hb)
		mt.AdvanceTime(600 * time.Millisecond)
		v, ok := received(m, hb)
		if !ok {
			t.Fatal("the heartbeat timer did not fire")
		}
		m.setTimerLocked(hb)
		if m.fireLocked(m.timerIndex(hb), v) {
			t.Fatal("a tick of the replaced ticker reached the node")
		}
	})
}

func TestPeriodicTimerFiresEveryIntervalFromSet(t *testing.T) {
	m, mt := newTimedMember(t)
	m.mu.Lock()
	defer m.mu.Unlock()
	hb := raft.TimerHeartbeat

	mt.AdvanceTime(300 * time.Millisecond)
	setAt := mt.Now()
	m.setTimerLocked(hb)

	var fires []time.Duration
	for step := 0; step < 25; step++ {
		mt.AdvanceTime(100 * time.Millisecond)
		if v, ok := received(m, hb); ok {
			if !m.fireLocked(m.timerIndex(hb), v) {
				t.Fatalf("the tick at %v after the set did not reach the node", v.Sub(setAt))
			}
			fires = append(fires, v.Sub(setAt))
		}
	}
	want := []time.Duration{500, 1000, 1500, 2000, 2500}
	if len(fires) != len(want) {
		t.Fatalf("ticks at %v after the set, want every 500ms", fires)
	}
	for i := range want {
		if fires[i] != want[i]*time.Millisecond {
			t.Fatalf("ticks at %v after the set, want every 500ms", fires)
		}
	}
}

func TestTimerDuration(t *testing.T) {
	fixed := protocol.TimerSpec{MinMs: 500, MaxMs: 500}
	if d := timerDuration(fixed); d != 500*time.Millisecond {
		t.Errorf("fixed duration %v, want 500ms", d)
	}
	ranged := protocol.TimerSpec{MinMs: 1500, MaxMs: 3000}
	for i := 0; i < 200; i++ {
		if d := timerDuration(ranged); d < 1500*time.Millisecond || d >= 3000*time.Millisecond {
			t.Fatalf("drawn duration %v outside [1500ms, 3000ms)", d)
		}
	}
}

func TestTooManyTimersPanics(t *testing.T) {
	checkTimerSpecs(make([]protocol.TimerSpec, maxTimers))
	defer func() {
		if recover() == nil {
			t.Fatal("no panic for more timers than slots")
		}
	}()
	checkTimerSpecs(make([]protocol.TimerSpec, maxTimers+1))
}
