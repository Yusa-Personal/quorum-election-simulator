package sim

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core"
	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// savedCheckpoint is a Raft cluster of four: each member is at a term of its own, far above
// what a fresh cluster reaches in a test, and has voted for member 0.
func savedCheckpoint() core.Checkpoint {
	cp := core.Checkpoint{Version: core.CheckpointVersion, Protocol: "raft", Members: 4, States: map[int][]byte{}}
	for id := 0; id < cp.Members; id++ {
		cp.States[id] = fmt.Appendf(nil, `{"term":%d,"votedFor":0}`, 100+id)
	}
	return cp
}

// startPaused starts a session whose clock stands still, so that its members keep the state
// they start with, and waits until every member has started.
func startPaused(t *testing.T, proto string) (*Session, *eventLog) {
	t.Helper()
	log := &eventLog{}
	s := New(Config{Members: 3, TimeScale: 1, Protocol: proto}, log.add)
	s.Pause()
	s.Start()
	t.Cleanup(s.Close)
	waitStarted(t, log, 0, 3)
	return s, log
}

// waitStarted waits until the members of a cluster have all started since index from: the
// election timer is the last event each one emits on its own.
func waitStarted(t *testing.T, log *eventLog, from, members int) {
	t.Helper()
	for id := 0; id < members; id++ {
		log.indexFrom(t, from, fmt.Sprintf("the timer of member %d", id), isMember(core.EventElectionTimer, id))
	}
}

func mustCheckpoint(t *testing.T, s *Session) core.Checkpoint {
	t.Helper()
	cp, err := s.Checkpoint()
	if err != nil {
		t.Fatalf("Checkpoint() error: %v", err)
	}
	return cp
}

// within fails the test when f does not return in time.
func within(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s did not return", what)
	}
}

// terms returns the term each member of a checkpoint had persisted.
func terms(t *testing.T, cp core.Checkpoint) []int {
	t.Helper()
	out := make([]int, cp.Members)
	for id, state := range cp.States {
		var d struct{ Term int }
		if err := json.Unmarshal(state, &d); err != nil {
			t.Fatalf("state %q of member %d: %v", state, id, err)
		}
		out[id] = d.Term
	}
	return out
}

// checkFollowers checks that statuses are those of live Followers at terms, in ID order.
func checkFollowers(t *testing.T, what string, statuses []core.Event, terms []int) {
	t.Helper()
	var want []core.Event
	for id, term := range terms {
		want = append(want, core.Event{Type: core.EventStatus, Member: id, Role: "Follower", Term: term, LeaderID: -1, Alive: true})
	}
	if !reflect.DeepEqual(statuses, want) {
		t.Errorf("%s: %+v, want %+v", what, statuses, want)
	}
}

// checkInstalled checks that the snapshot, the checkpoint and the events since index from
// are those of the paused cluster of cp.
func checkInstalled(t *testing.T, s *Session, log *eventLog, from int, cp core.Checkpoint) {
	t.Helper()
	snap, now := s.Snapshot(), mustCheckpoint(t, s) // Before anything that waits
	if snap[0].Type != core.EventQuorumStarted || snap[0].Members != cp.Members || len(snap) != cp.Members+2 {
		t.Fatalf("Snapshot() = %+v, want a cluster of %d", snap, cp.Members)
	}
	want := terms(t, cp)
	checkFollowers(t, "statuses in Snapshot()", snap[1:len(snap)-1], want)
	if !reflect.DeepEqual(now, cp) {
		t.Errorf("Checkpoint() = %+v, want %+v", now, cp)
	}

	started := log.indexFrom(t, from, "quorum_started", isType(core.EventQuorumStarted))
	if e := log.since(started)[0]; e.Members != cp.Members || e.Protocol != "raft" {
		t.Errorf("quorum_started = %+v, want %d members of raft", e, cp.Members)
	}
	waitStarted(t, log, started, cp.Members)
	first := make([]core.Event, cp.Members)
	for id := range first {
		first[id] = log.waitFrom(t, started, "a status", isMember(core.EventStatus, id))
	}
	checkFollowers(t, "first status events", first, want)
}

// A cluster that elected a leader comes back from its checkpoint after a restart to another
// size, and goes on from there without a term that falls.
func TestRestoreAfterRestart(t *testing.T) {
	t.Parallel()
	s, log := startRevivable(t, "raft")
	log.waitFor(t, "member 1 in the cluster", rejoined)
	s.Pause()
	// A member may still be handling what it received before the pause.
	cp := mustCheckpoint(t, s)
	for settled := false; !settled; {
		time.Sleep(100 * time.Millisecond)
		next := mustCheckpoint(t, s)
		settled, cp = reflect.DeepEqual(next, cp), next
	}
	saved := terms(t, cp)
	if saved[1] == 0 {
		t.Fatalf("checkpoint after an election: terms %v, want member 1 above 0", saved)
	}

	from := log.len()
	s.Restart(5)
	log.indexFrom(t, from, "the restarted cluster", func(e core.Event) bool {
		return e.Type == core.EventQuorumStarted && e.Members == 5
	})
	from = log.len()
	within(t, "Restore", func() {
		if err := s.Restore(cp); err != nil {
			t.Errorf("Restore() error: %v", err)
		}
	})
	restored := log.indexFrom(t, from, "the restored cluster", isType(core.EventQuorumStarted))
	checkInstalled(t, s, log, restored, cp)

	s.Resume()
	log.waitFrom(t, restored, "a leader of the restored cluster", isType(core.EventBecameLeader))
	for _, e := range log.since(restored) {
		if e.Type == core.EventStatus && e.Term < saved[e.Member] {
			t.Errorf("member %d fell below its saved term %d: %+v", e.Member, saved[e.Member], e)
		}
	}
}

// A cluster whose members all stopped is replaced too, also before its automatic restart.
func TestRestoreAfterMembersStopped(t *testing.T) {
	t.Parallel()
	s, log := startPaused(t, "raft")
	for id := 0; id < 3; id++ {
		s.Kill(id)
	}
	log.waitFor(t, "quorum_ended", isType(core.EventQuorumEnded))
	from := log.len()
	if err := s.Restore(savedCheckpoint()); err != nil {
		t.Fatalf("Restore() error: %v", err)
	}
	checkInstalled(t, s, log, from, savedCheckpoint())
}

// Restore keeps the clock paused and closes the slow window of the cluster it replaces.
func TestRestoreWhilePausedEndsSlowWindow(t *testing.T) {
	t.Parallel()
	s, log := waitSlowed(t)
	s.Pause()
	if c := lastClock(s); c != slowClockEvent(true, 1, electionSlowdown, true) {
		t.Fatalf("clock before the restore: %+v, want paused in a slow window", c)
	}
	from := log.len()
	if err := s.Restore(savedCheckpoint()); err != nil {
		t.Fatalf("Restore() error: %v", err)
	}
	if c := lastClock(s); c != clockEvent(true, 1) {
		t.Errorf("clock after the restore: %+v, want %+v", c, clockEvent(true, 1))
	}
	checkInstalled(t, s, log, from, savedCheckpoint())
	started := log.indexFrom(t, from, "quorum_started", isType(core.EventQuorumStarted))
	var clocks []core.Event
	for _, e := range log.since(from)[:started-from] {
		if e.Type == core.EventClock {
			clocks = append(clocks, e)
		}
	}
	if want := []core.Event{clockEvent(true, 1)}; !reflect.DeepEqual(clocks, want) {
		t.Errorf("clock events before the restored quorum_started: %+v, want %+v", clocks, want)
	}
}

func lastClock(s *Session) core.Event {
	snap := s.Snapshot()
	return snap[len(snap)-1]
}

// Neither a requested nor an automatic restart applies the checkpoint again, and a restart
// that keeps the size keeps the restored one.
func TestRestartAfterRestoreIsFresh(t *testing.T) {
	fresh := core.Checkpoint{Version: core.CheckpointVersion, Protocol: "raft", Members: 4, States: map[int][]byte{}}
	t.Run("requested", func(t *testing.T) {
		t.Parallel()
		s, log := startPaused(t, "raft")
		if err := s.Restore(savedCheckpoint()); err != nil {
			t.Fatalf("Restore() error: %v", err)
		}
		from := log.len()
		s.Restart(0)
		// A late status of the restored cluster may still come before this one.
		started := log.indexFrom(t, from, "the fresh cluster", isType(core.EventQuorumStarted))
		checkInstalled(t, s, log, started, fresh)
	})
	t.Run("automatic", func(t *testing.T) {
		t.Parallel()
		s, log := startPaused(t, "raft")
		if err := s.Restore(savedCheckpoint()); err != nil {
			t.Fatalf("Restore() error: %v", err)
		}
		from := log.len()
		for id := 0; id < 4; id++ {
			s.Kill(id)
		}
		s.Resume()
		started := log.indexFrom(t, from, "the fresh cluster", isType(core.EventQuorumStarted))
		waitStarted(t, log, started, 4)
		first := make([]core.Event, 4)
		for id := range first {
			first[id] = log.waitFrom(t, started, "a status", isMember(core.EventStatus, id))
		}
		checkFollowers(t, "first status events", first, []int{0, 0, 0, 0})
	})
}

// A restart requested before the restore, and not yet carried out, does not replace the
// restored cluster. The sink holds the session in the start of a cluster of one until both
// requests wait, and the session then takes either of them first.
func TestRestoreOverridesPendingRestart(t *testing.T) {
	t.Parallel()
	entered, release := make(chan struct{}), make(chan struct{})
	s := New(Config{Members: 3, TimeScale: 1}, func(e core.Event) {
		if e.Type == core.EventQuorumStarted && e.Members == 1 {
			entered <- struct{}{}
			<-release
		}
	})
	s.Pause()
	s.Start()
	t.Cleanup(s.Close)
	for i := 0; i < 20; i++ {
		s.Restart(1)
		<-entered
		s.Restart(5)
		restored := make(chan error, 1)
		go func() { restored <- s.Restore(savedCheckpoint()) }()
		time.Sleep(5 * time.Millisecond) // Let Restore reach the session
		release <- struct{}{}
		if err := <-restored; err != nil {
			t.Fatalf("Restore() error: %v", err)
		}
		time.Sleep(5 * time.Millisecond) // Room for a restart that was kept
		if got := mustCheckpoint(t, s); !reflect.DeepEqual(got, savedCheckpoint()) {
			t.Fatalf("round %d: Checkpoint() after the restore = %+v, want the restored cluster", i, got)
		}
	}
}

func TestRestoreOutsideRun(t *testing.T) {
	log := &eventLog{}
	s := New(Config{Members: 3, TimeScale: 1}, log.add)
	check := func(when string) {
		t.Helper()
		before := log.len()
		within(t, "Restore "+when, func() {
			if err := s.Restore(savedCheckpoint()); err == nil {
				t.Errorf("Restore() %s returned no error", when)
			}
		})
		if cp, err := s.Checkpoint(); err == nil {
			t.Errorf("Checkpoint() %s = %+v, want an error", when, cp)
		}
		if got := log.since(before); len(got) != 0 {
			t.Errorf("events of a refused restore %s: %+v", when, got)
		}
	}
	check("before Start")
	s.Start()
	log.waitFor(t, "first quorum", isType(core.EventQuorumStarted))
	s.Close()
	check("after Close")
}

// checkUndisturbed checks that restoring cp fails and leaves the paused session as it was.
func checkUndisturbed(t *testing.T, s *Session, log *eventLog, cp core.Checkpoint) {
	t.Helper()
	from, before := log.len(), s.Snapshot()
	if err := s.Restore(cp); err == nil {
		t.Error("Restore() returned no error")
	}
	time.Sleep(50 * time.Millisecond)
	if got := log.since(from); len(got) != 0 {
		t.Errorf("events of a refused restore: %+v, want none", got)
	}
	if after := s.Snapshot(); !reflect.DeepEqual(after, before) {
		t.Errorf("a refused restore changed the snapshot from %+v to %+v", before, after)
	}
}

func TestRestoreRefusesBadCheckpoint(t *testing.T) {
	s, log := startPaused(t, "raft")
	if err := s.Restore(savedCheckpoint()); err != nil { // A cluster with something to lose
		t.Fatalf("Restore() error: %v", err)
	}
	waitStarted(t, log, log.indexFrom(t, 0, "the restored cluster", func(e core.Event) bool {
		return e.Type == core.EventQuorumStarted && e.Members == 4
	}), 4)
	for name, change := range map[string]func(*core.Checkpoint){
		"version":          func(cp *core.Checkpoint) { cp.Version = 2 },
		"protocol":         func(cp *core.Checkpoint) { cp.Protocol = "bully" },
		"too few members":  func(cp *core.Checkpoint) { cp.Members, cp.States = MinMembers-1, nil },
		"too many members": func(cp *core.Checkpoint) { cp.Members = MaxMembers + 1 },
		"member ID":        func(cp *core.Checkpoint) { cp.States[4] = nil },
		"state":            func(cp *core.Checkpoint) { cp.States[2] = []byte("nope") },
	} {
		t.Run(name, func(t *testing.T) {
			cp := savedCheckpoint()
			change(&cp)
			checkUndisturbed(t, s, log, cp)
			if got := mustCheckpoint(t, s); !reflect.DeepEqual(got, savedCheckpoint()) {
				t.Errorf("Checkpoint() after a refused restore = %+v, want it unchanged", got)
			}
		})
	}
	// The session still takes commands.
	from := log.len()
	s.Restart(2)
	log.waitFrom(t, from, "a restart", isType(core.EventQuorumStarted))
}

// A cluster that passes validation but cannot be created is refused before the running one
// is stopped.
func TestRestoreFailureInRunKeepsCluster(t *testing.T) {
	log := &eventLog{}
	s := New(Config{Members: 3, TimeScale: 1}, log.add)
	proto := raft.Protocol()
	restore := proto.RestoreNode
	var calls atomic.Int32
	proto.RestoreNode = func(id int, members []int, state []byte) (protocol.Node, error) {
		if calls.Add(1) > 4 { // Restore itself validates all four members
			return nil, errors.New("no longer")
		}
		return restore(id, members, state)
	}
	s.protocol = proto
	s.Pause()
	s.Start()
	t.Cleanup(s.Close)
	waitStarted(t, log, 0, 3)
	checkUndisturbed(t, s, log, savedCheckpoint())
	if n := calls.Load(); n != 5 {
		t.Errorf("RestoreNode was called %d times, want the failure in the session goroutine at call 5", n)
	}
}

func TestCheckpointRefusedUnderBully(t *testing.T) {
	s, log := startPaused(t, "bully")
	if cp, err := s.Checkpoint(); err == nil {
		t.Errorf("Checkpoint() = %+v, want an error", cp)
	}
	checkUndisturbed(t, s, log, savedCheckpoint())
	cp := savedCheckpoint()
	cp.Protocol, cp.States = "bully", nil
	checkUndisturbed(t, s, log, cp)
}

// Restore returns whenever Close overtakes it, among other commands, and a cluster that it
// still installed is stopped.
func TestRestoreRacesWithClose(t *testing.T) {
	t.Parallel()
	for i := 0; i < 60; i++ {
		log := &eventLog{}
		s := New(Config{Members: 3, TimeScale: 1}, log.add)
		s.Start()
		begin := make(chan struct{})
		var wg sync.WaitGroup
		run := func(f func()) {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-begin
				f()
			}()
		}
		for j := 0; j < 3; j++ {
			run(func() {
				for k := 0; k < 5; k++ {
					_ = s.Restore(savedCheckpoint()) // Fails once Close has begun
				}
			})
		}
		run(func() { s.Restart(5) })
		run(func() {
			_, _ = s.Checkpoint()
			s.Snapshot()
		})
		run(func() {
			time.Sleep(time.Duration(i) * 20 * time.Microsecond)
			s.Close()
		})
		within(t, "Restore racing with Close", func() {
			close(begin)
			wg.Wait()
		})
		if err := s.Restore(savedCheckpoint()); err == nil {
			t.Fatal("Restore() after Close returned no error")
		}
	}
}
