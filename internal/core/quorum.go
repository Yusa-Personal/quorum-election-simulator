package core

import (
	"context"
	"math/rand"
	"sort"
	"sync"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
	"github.com/sirupsen/logrus"
)

// defaultProtocol is the protocol that runs when none is chosen.
func defaultProtocol() *protocol.Protocol {
	return raft.Protocol()
}

type QuorumEventNotifier interface {
	NotifyMemberRemoved(memberID int)
	NotifyLeaderElected(leaderID int)
	NotifyQuorumEnded()
}

type noOpNotifier struct{}

func NewNoOpNotifier() QuorumEventNotifier {
	return &noOpNotifier{}
}

func (n *noOpNotifier) NotifyMemberRemoved(memberID int) {
	logrus.Debugf("[NoOpNotifier] Member %d removed.", memberID)
}

func (n *noOpNotifier) NotifyLeaderElected(leaderID int) {
	logrus.Debugf("[NoOpNotifier] Leader elected: %d.", leaderID)
}

func (n *noOpNotifier) NotifyQuorumEnded() {
	logrus.Debugf("[NoOpNotifier] Quorum ended.")
}

type Networker interface {
	Send(msg protocol.Message)
	SendTo(msg protocol.Message, toMemberID int)
}

// DirectNetworker uses a map of channels for O(1) non-blocking sends.
type DirectNetworker struct {
	inboxes map[int]chan protocol.Message
}

func NewDirectNetworker(inboxes map[int]chan protocol.Message) *DirectNetworker {
	return &DirectNetworker{inboxes: inboxes}
}

func (dn *DirectNetworker) Send(msg protocol.Message) {
	// Broadcast to all
	for id := range dn.inboxes {
		if id != msg.From {
			dn.SendTo(msg, id)
		}
	}
}

func (dn *DirectNetworker) SendTo(msg protocol.Message, toMemberID int) {
	if ch, ok := dn.inboxes[toMemberID]; ok {
		select {
		case ch <- msg:
			// Success
		default:
			logrus.Warnf("DirectNetworker: Dropped message from %d to %d (type %v) - Channel Full", msg.From, toMemberID, msg.Type)
		}
	} else {
		logrus.Debugf("DirectNetworker: Target %d not found", toMemberID)
	}
}

// observedNetworker reports each message to the observer, then delivers it, after an
// optional delay on timer that simulates network latency.
type observedNetworker struct {
	inner    Networker
	observer Observer
	latency  func() time.Duration
	timer    Timer
	// describe says what the observer shows of a message; nil means the default
	// protocol's DescribeMessage.
	describe func(protocol.Message) protocol.MessageInfo
}

func (n *observedNetworker) Send(msg protocol.Message) {
	n.inner.Send(msg)
}

func (n *observedNetworker) SendTo(msg protocol.Message, toMemberID int) {
	var delay time.Duration
	if n.latency != nil {
		delay = n.latency()
	}
	describe := n.describe
	if describe == nil {
		describe = defaultProtocol().DescribeMessage
	}
	e := messageEvent(msg, describe(msg))
	e.DurationMs = delay.Milliseconds()
	n.observer.OnEvent(e)

	if delay <= 0 {
		n.inner.SendTo(msg, toMemberID)
		return
	}
	// A message still in flight when its receiver stops lands in an inbox nobody reads, as
	// on a real network. Sends never block, so this is safe after the quorum stops.
	n.timer.AfterFunc(delay, func() { n.inner.SendTo(msg, toMemberID) })
}

type Quorum struct {
	members map[int]*Member
	mu      sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc

	notifier   QuorumEventNotifier
	observer   Observer
	internalWg sync.WaitGroup

	quorumEndedOnce sync.Once
}

func NewQuorum(n int, timer Timer, notifier QuorumEventNotifier) *Quorum {
	return NewQuorumWithOptions(n, timer, Options{Notifier: notifier})
}

// Options configures NewQuorumWithOptions. Zero values keep NewQuorum's behavior.
type Options struct {
	Notifier QuorumEventNotifier
	// Observer receives every member's events; nil discards them.
	Observer Observer
	// Latency, if set, delays each message by the duration it returns, measured in
	// the timer's time. It must be safe for concurrent use.
	Latency func() time.Duration
	// Protocol is the protocol every member runs; nil means raft.Protocol().
	Protocol *protocol.Protocol
}

func NewQuorumWithOptions(n int, timer Timer, opts Options) *Quorum {
	proto := opts.Protocol
	if proto == nil {
		proto = defaultProtocol()
	}
	checkTimerSpecs(proto.Timers)
	childCtx, cancel := context.WithCancel(context.Background())

	notifier, observer := opts.Notifier, opts.Observer
	if notifier == nil {
		notifier = NewNoOpNotifier()
	}
	if observer == nil {
		observer = noOpObserver{}
	}

	q := &Quorum{
		members:         make(map[int]*Member),
		ctx:             childCtx,
		cancel:          cancel,
		notifier:        notifier,
		observer:        observer,
		internalWg:      sync.WaitGroup{},
		quorumEndedOnce: sync.Once{},
	}

	// Phase 1: Pre-allocate all channels (Inboxes)
	inboxes := make(map[int]chan protocol.Message, n)
	for i := 0; i < n; i++ {
		inboxes[i] = make(chan protocol.Message, 100)
	}

	// Phase 2: Create Lock-Free Networker, reporting each message before it is delivered
	networker := &observedNetworker{inner: NewDirectNetworker(inboxes), observer: observer, latency: opts.Latency, timer: timer, describe: proto.DescribeMessage}

	// Phase 3: Create Members with injected dependencies
	allMemberIDs := make([]int, 0, n)
	for i := 0; i < n; i++ {
		allMemberIDs = append(allMemberIDs, i)
	}

	for i := 0; i < n; i++ {
		// Pass the pre-allocated inbox to the member
		q.members[i] = newProtocolMember(childCtx, proto, i, timer, networker, notifier, observer, allMemberIDs, inboxes[i], &q.internalWg)
	}
	return q
}

func (q *Quorum) Start() {
	q.mu.Lock()
	defer q.mu.Unlock()
	logrus.Infof("Starting quorum with %d members", len(q.members))
	q.observer.OnEvent(Event{Type: EventQuorumStarted, Members: len(q.members)})

	// Start all members
	for _, m := range q.members {
		q.internalWg.Add(1)
		go m.Run()
	}

	// Monitor for all members stopping
	go func() {
		q.internalWg.Wait()
		q.quorumEndedOnce.Do(func() {
			logrus.Info("All members stopped. Auto-terminating Quorum.")
			q.notifier.NotifyQuorumEnded()
			q.observer.OnEvent(Event{Type: EventQuorumEnded, Members: len(q.members)})
			q.cancel()
		})
	}()
}

// KillMember to stop member's heartbeat/processing
func (q *Quorum) KillMember(id int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if m, ok := q.members[id]; ok && m.IsAlive() {
		m.Stop()
		logrus.Infof("CLI Command: Member %d is now unresponsive (killed).", id)
		q.notifier.NotifyMemberRemoved(id)
	} else {
		logrus.Warnf("CLI Command: Member %d not found or already dead.", id)
	}
}

func (q *Quorum) Stop() {
	q.mu.Lock()
	defer q.mu.Unlock()

	logrus.Info("Stopping quorum...")
	for _, m := range q.members {
		if m.IsAlive() {
			m.Stop()
		}
	}
	q.cancel()
	q.internalWg.Wait()
	logrus.Info("Quorum stopped.")
}

func (q *Quorum) Done() <-chan struct{} {
	return q.ctx.Done()
}

// Size returns the configured number of members.
func (q *Quorum) Size() int {
	return len(q.members)
}

// Snapshot returns one EventStatus per member, ordered by ID, so a viewer that joins
// mid-run can draw the current state before following the event stream.
func (q *Quorum) Snapshot() []Event {
	q.mu.Lock()
	defer q.mu.Unlock()

	events := make([]Event, 0, len(q.members))
	for id := 0; id < len(q.members); id++ {
		m := q.members[id]
		events = append(events, statusEvent(m.Status(), m.IsAlive()))
	}
	return events
}

// SplitVote makes two members time out together, so both become candidates for the same
// term and race for votes. It picks two eligible members (alive, running, not halted, not
// leader, below raft.MaxElectionFailures) that share a term, the highest such term, and
// applies an ordinary election timeout to the lower ID, then to the higher ID. Every member
// stays locked from the eligibility check to the second timeout, so either both start an
// election or nothing changes, both start the same term, and no event is handled between
// the two. It returns false, having changed nothing, when no such pair exists.
// It works only for a quorum that runs Raft.
func (q *Quorum) SplitVote() bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	// Every path that takes a member lock and q.mu takes q.mu first, and no other code
	// holds two member locks, so taking them all in ascending ID order cannot deadlock.
	ids := make([]int, 0, len(q.members))
	for id := range q.members {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	for _, id := range ids {
		q.members[id].mu.Lock()
	}
	defer func() {
		for _, id := range ids {
			q.members[id].mu.Unlock()
		}
	}()

	byTerm := make(map[int][]*Member)
	for _, id := range ids {
		m := q.members[id]
		// Node state is read directly: Status and Stop take m.mu themselves.
		s := m.node.Status()
		if m.ctx.Err() != nil || !m.started || s.Halted || s.Role == raft.Leader.String() || s.Failures >= raft.MaxElectionFailures {
			continue
		}
		byTerm[s.Term] = append(byTerm[s.Term], m)
	}
	term := -1
	for t, ms := range byTerm {
		if len(ms) >= 2 && t > term {
			term = t
		}
	}
	if term < 0 {
		return false
	}

	// Members were appended in ascending ID order, so a < b keeps the lower ID first.
	pool := byTerm[term]
	a := rand.Intn(len(pool))
	b := rand.Intn(len(pool) - 1)
	if b >= a {
		b++
	}
	if a > b {
		a, b = b, a
	}
	logrus.Infof("Split vote: members %d and %d time out together at term %d", pool[a].ID, pool[b].ID, term)
	for _, m := range []*Member{pool[a], pool[b]} {
		m.handleLocked(func() []protocol.Output { return m.node.OnTimer(raft.TimerElection) })
	}
	return true
}
