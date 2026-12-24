package core

import (
	"context"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
	"github.com/sirupsen/logrus"
)

// maxTimers is the number of timer slots in a member's event loop. A protocol that
// declares more timers is refused by NewQuorumWithOptions.
const maxTimers = 4

// timerDuration is the spec's fixed duration, or one drawn from [MinMs, MaxMs). Only a
// spec with MaxMs > MinMs draws a random number.
func timerDuration(spec protocol.TimerSpec) time.Duration {
	ms := spec.MinMs
	if spec.MaxMs > spec.MinMs {
		ms += int64(rand.Intn(int(spec.MaxMs - spec.MinMs)))
	}
	return time.Duration(ms) * time.Millisecond
}

// namedTimer is one entry of a member's timer table: an ITicker for a periodic spec,
// an ITimer otherwise. It is used only under the member's mu, except for its channel,
// which the event loop reads.
type namedTimer struct {
	spec   protocol.TimerSpec
	timer  ITimer
	ticker ITicker
	// armed is true from a set until a cancel, or until a one-shot timer's fire is
	// delivered. deadline is the time of the first fire the last set scheduled: a fire
	// stamped earlier was scheduled before that set and is stale.
	armed    bool
	deadline time.Time
}

func (t *namedTimer) c() <-chan time.Time {
	if t.ticker != nil {
		return t.ticker.C()
	}
	return t.timer.C()
}

// drain discards a value sent but not received, so that it cannot stand in for the
// next fire.
func (t *namedTimer) drain() {
	select {
	case <-t.c():
	default:
	}
}

func (t *namedTimer) stop() {
	if t.ticker != nil {
		t.ticker.Stop()
	} else {
		t.timer.Stop()
	}
	t.drain()
}

// newTimerTable creates one stopped timer per spec, in the order of specs.
func newTimerTable(timer Timer, specs []protocol.TimerSpec) []*namedTimer {
	table := make([]*namedTimer, 0, len(specs))
	for _, spec := range specs {
		t := &namedTimer{spec: spec}
		d := time.Duration(spec.MinMs) * time.Millisecond
		if spec.Periodic {
			t.ticker = timer.NewTicker(d)
		} else {
			t.timer = timer.NewTimer(d)
		}
		t.stop()
		table = append(table, t)
	}
	return table
}

// checkTimerSpecs panics when a protocol declares more timers than a member's event
// loop has slots for.
func checkTimerSpecs(specs []protocol.TimerSpec) {
	if len(specs) > maxTimers {
		panic(fmt.Sprintf("core: protocol declares %d timers; a member supports at most %d", len(specs), maxTimers))
	}
}

// Member runs one raft.Node: it turns inbox messages and timer ticks into node events
// and executes the outputs the node returns.
type Member struct {
	ID    int
	Inbox chan protocol.Message

	mu   sync.Mutex // Guards node; held while an event is handled
	node *raft.Node

	ctx    context.Context
	cancel context.CancelFunc

	timer     Timer
	networker Networker
	notifier  QuorumEventNotifier
	observer  Observer
	wg        *sync.WaitGroup

	lastStatus raft.Status // Last status sent to observer; guarded by mu

	// timers is the timer table, one entry per timer of raft's list. Run creates it
	// under mu; afterwards it is used only under mu, except that the event loop reads
	// the channels.
	timers []*namedTimer
	// started is set under mu when Run has created the timer table.
	started bool
}

func NewMember(ctx context.Context, id int, timer Timer, networker Networker, notifier QuorumEventNotifier, initialPeers []int, inbox chan protocol.Message, wg *sync.WaitGroup) *Member {
	return newMember(ctx, id, timer, networker, notifier, nil, initialPeers, inbox, wg)
}

func newMember(ctx context.Context, id int, timer Timer, networker Networker, notifier QuorumEventNotifier, observer Observer, initialPeers []int, inbox chan protocol.Message, wg *sync.WaitGroup) *Member {
	memberCtx, cancel := context.WithCancel(ctx)
	if observer == nil {
		observer = noOpObserver{}
	}

	return &Member{
		ID:        id,
		Inbox:     inbox, // Use injected inbox
		node:      raft.NewNode(id, initialPeers),
		ctx:       memberCtx,
		cancel:    cancel,
		timer:     timer,
		networker: networker,
		notifier:  notifier,
		observer:  observer,
		wg:        wg,
	}
}

func (m *Member) Run() {
	defer m.wg.Done()
	logrus.Infof("Member %d: Started Raft Node", m.ID)

	m.mu.Lock()
	// Every timer is created stopped; then the Countdown timer is armed, as the node's
	// Start would ask. Periodic timers stay stopped until the node sets them.
	m.timers = newTimerTable(m.timer, raft.Protocol().Timers)
	countdown := -1
	var timeout time.Duration
	for i, t := range m.timers {
		if t.spec.Countdown {
			countdown = i
			timeout = m.armLocked(i)
			break
		}
	}
	m.started = true
	m.lastStatus = m.node.Status()
	// A member stopped before it started has already published stopped; stay silent.
	if m.ctx.Err() == nil {
		m.observer.OnEvent(statusEvent(m.lastStatus, true))
		if countdown >= 0 {
			m.observer.OnEvent(Event{Type: EventElectionTimer, Member: m.ID, DurationMs: timeout.Milliseconds()})
		}
	}
	// The event loop has one fixed slot per timer; an unused slot is a nil channel,
	// which never delivers.
	var slots [maxTimers]<-chan time.Time
	for i, t := range m.timers {
		slots[i] = t.c()
	}
	m.mu.Unlock()

	for {
		select {
		case <-m.ctx.Done():
			m.mu.Lock()
			for _, t := range m.timers {
				t.stop()
			}
			m.mu.Unlock()
			return

		case msg := <-m.Inbox:
			m.handle(func() []raft.Output { return m.node.OnMessage(msg) })

		case v := <-slots[0]:
			m.fire(0, v)
		case v := <-slots[1]:
			m.fire(1, v)
		case v := <-slots[2]:
			m.fire(2, v)
		case v := <-slots[3]:
			m.fire(3, v)
		}
	}
}

// fire hands the fire of timer i, stamped v, to the node.
func (m *Member) fire(i int, v time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.fireLocked(i, v)
}

// fireLocked hands the fire of timer i, stamped v, to the node, unless it is stale: the
// timer is no longer armed, or v is earlier than the first fire of the last set, so
// an earlier set scheduled it. It reports whether the node received it. The caller
// holds mu.
func (m *Member) fireLocked(i int, v time.Time) bool {
	t := m.timers[i]
	if m.ctx.Err() != nil || !t.armed || v.Before(t.deadline) {
		return false
	}
	if !t.spec.Periodic {
		t.armed = false
	}
	m.handleLocked(m.timerEvent(t.spec.Name))
	return true
}

// timerEvent is the node's handler for the named timer.
func (m *Member) timerEvent(name protocol.TimerName) func() []raft.Output {
	switch name {
	case raft.TimerElection:
		return m.node.OnElectionTimeout
	case raft.TimerHeartbeat:
		return m.node.OnHeartbeatTick
	case raft.TimerQuorumCheck:
		return m.node.OnQuorumCheck
	}
	panic(fmt.Sprintf("core: no handler for timer %q", name))
}

// timerIndex is the position of the named timer in the table.
func (m *Member) timerIndex(name protocol.TimerName) int {
	for i, t := range m.timers {
		if t.spec.Name == name {
			return i
		}
	}
	panic(fmt.Sprintf("core: unknown timer %q", name))
}

// armLocked (re)arms timer i for a duration from its spec and returns that duration.
// It discards a value left in the timer's channel. The caller holds mu.
func (m *Member) armLocked(i int) time.Duration {
	t := m.timers[i]
	d := timerDuration(t.spec)
	t.stop()
	t.deadline = m.timer.Now().Add(d)
	if t.ticker != nil {
		t.ticker.Reset(d)
	} else {
		t.timer.Reset(d)
	}
	t.armed = true
	return d
}

// setTimerLocked arms the named timer, replacing it if it is armed. Arming the
// Countdown timer reports election_timer. The caller holds mu.
func (m *Member) setTimerLocked(name protocol.TimerName) {
	i := m.timerIndex(name)
	d := m.armLocked(i)
	if m.timers[i].spec.Countdown {
		m.observer.OnEvent(Event{Type: EventElectionTimer, Member: m.ID, DurationMs: d.Milliseconds()})
	}
}

// cancelTimerLocked disarms the named timer and discards a value left in its channel.
// Cancelling the Countdown timer always reports election_timer_stopped, armed or not.
// The caller holds mu.
func (m *Member) cancelTimerLocked(name protocol.TimerName) {
	i := m.timerIndex(name)
	t := m.timers[i]
	t.stop()
	t.armed = false
	if t.spec.Countdown {
		m.observer.OnEvent(Event{Type: EventElectionTimerStopped, Member: m.ID})
	}
}

func (m *Member) handle(event func() []raft.Output) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.handleLocked(event)
}

// handleLocked applies one node event and publishes the resulting status; the caller
// holds mu.
func (m *Member) handleLocked(event func() []raft.Output) {
	// A stopped member processes nothing, even if select picked an event over ctx.Done
	if m.ctx.Err() != nil {
		return
	}
	m.apply(event())

	if s := m.node.Status(); s != m.lastStatus {
		m.lastStatus = s
		m.observer.OnEvent(statusEvent(s, m.ctx.Err() == nil))
	}
}

func (m *Member) apply(outputs []raft.Output) {
	for _, out := range outputs {
		switch o := out.(type) {
		case raft.Send:
			m.networker.SendTo(o.Msg, o.Msg.To)
		case raft.ResetElectionTimer:
			m.setTimerLocked(raft.TimerElection)
		case raft.StopElectionTimer:
			m.cancelTimerLocked(raft.TimerElection)
		case raft.StartHeartbeats:
			m.setTimerLocked(raft.TimerQuorumCheck)
			m.setTimerLocked(raft.TimerHeartbeat)
		case raft.StopHeartbeats:
			m.cancelTimerLocked(raft.TimerHeartbeat)
			m.cancelTimerLocked(raft.TimerQuorumCheck)
		case raft.BecameFollower:
			logrus.Infof("Member %d: Becoming Follower for term %d", m.ID, o.Term)
			m.observer.OnEvent(Event{Type: EventBecameFollower, Member: m.ID, Term: o.Term})
		case raft.StartedElection:
			logrus.Infof("Member %d: Starting election for term %d (Failures: %d)", m.ID, o.Term, o.Failures)
			m.observer.OnEvent(Event{Type: EventElectionStarted, Member: m.ID, Term: o.Term, Failures: o.Failures})
		case raft.VoteGranted:
			logrus.Infof("Member %d: Voted for %d in term %d", m.ID, o.Candidate, o.Term)
			m.observer.OnEvent(Event{Type: EventVoteGranted, Member: m.ID, Peer: o.Candidate, Term: o.Term})
		case raft.BecameLeader:
			logrus.Infof("Member %d: Won election for term %d with %d votes", m.ID, o.Term, o.Votes)
			m.observer.OnEvent(Event{Type: EventBecameLeader, Member: m.ID, Term: o.Term, Votes: o.Votes})
			m.notifier.NotifyLeaderElected(m.ID)
		case raft.LostQuorum:
			logrus.Warnf("Member %d: Lost quorum (contacted %d peers). Stepping down.", m.ID, o.Contacted)
			m.observer.OnEvent(Event{Type: EventLostQuorum, Member: m.ID, Contacted: o.Contacted})
		case raft.Halted:
			logrus.Errorf("Member %d: Exceeded max election failures (%d). Stopping.", m.ID, raft.MaxElectionFailures)
			m.observer.OnEvent(Event{Type: EventHalted, Member: m.ID, Failures: o.Failures})
			m.stopLocked()
		}
	}
}

// Status returns a copy of the node's state; safe to call from any goroutine.
func (m *Member) Status() raft.Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.node.Status()
}

// Stop waits for the event being handled, so a status published by that event can never
// follow the stopped event and make a dead member look alive again.
func (m *Member) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
}

// stopLocked stops the member; the caller holds mu.
func (m *Member) stopLocked() {
	m.cancel()
	logrus.Infof("Member %d: Stopped.", m.ID)
	m.observer.OnEvent(Event{Type: EventStopped, Member: m.ID})
}

func (m *Member) IsAlive() bool {
	return m.ctx.Err() == nil
}
