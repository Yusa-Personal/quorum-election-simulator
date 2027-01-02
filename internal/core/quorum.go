package core

import (
	"context"
	"fmt"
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
	NotifyQuorumEnded()
}

type noOpNotifier struct{}

func NewNoOpNotifier() QuorumEventNotifier {
	return &noOpNotifier{}
}

func (n *noOpNotifier) NotifyMemberRemoved(memberID int) {
	logrus.Debugf("[NoOpNotifier] Member %d removed.", memberID)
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
	// on a real network; ReviveMember discards what gathered there. Sends never block, so
	// this is safe after the quorum stops.
	n.timer.AfterFunc(delay, func() { n.inner.SendTo(msg, toMemberID) })
}

type Quorum struct {
	members map[int]*Member // Guarded by mu: ReviveMember replaces entries
	size    int             // Number of members; never changes
	started bool            // Whether Start has run; guarded by mu
	mu      sync.Mutex

	ctx    context.Context
	cancel context.CancelFunc

	notifier   QuorumEventNotifier
	observer   Observer
	proto      *protocol.Protocol           // What every member runs
	protocol   string                       // Name of Options.Protocol; empty when it was nil
	scenarios  map[string]protocol.Scenario // The protocol's scenarios; never written
	internalWg sync.WaitGroup
	// durable holds each member's persisted state across stops and revives. The map is never
	// written after construction; each slot has its own lock.
	durable map[int]*durableSlot
	// newMember creates a member that runs node on the inbox of member id.
	newMember func(id int, node protocol.Node) *Member
	// reviveNode creates the node a stopped member id comes back with; nil means that the
	// protocol does not allow a revive.
	reviveNode func(id int) (protocol.Node, error)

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
	// Protocol is the protocol every member runs, and EventQuorumStarted carries its name;
	// nil means raft.Protocol(), and the event then names no protocol.
	Protocol *protocol.Protocol
}

func NewQuorumWithOptions(n int, timer Timer, opts Options) *Quorum {
	q, _ := newQuorum(n, timer, opts, nil, nil) // Only restoring a node can fail
	return q
}

// newQuorum creates a quorum of n members. Each one gets a new node, or, when restore is not
// nil, the node that restore returns for its entry in states, which also becomes its durable
// state.
func newQuorum(n int, timer Timer, opts Options, states map[int][]byte, restore func(id int, members []int, state []byte) (protocol.Node, error)) (*Quorum, error) {
	proto, chosen := opts.Protocol, ""
	if proto == nil {
		proto = defaultProtocol()
	} else {
		chosen = proto.Name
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
		size:            n,
		ctx:             childCtx,
		cancel:          cancel,
		notifier:        notifier,
		observer:        observer,
		proto:           proto,
		protocol:        chosen,
		scenarios:       proto.Scenarios,
		internalWg:      sync.WaitGroup{},
		durable:         make(map[int]*durableSlot, n),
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
	allMemberIDs := memberIDs(n)

	q.newMember = func(id int, node protocol.Node) *Member {
		// Pass the pre-allocated inbox to the member
		return newProtocolMember(childCtx, proto, node, q.durable[id], id, timer, networker, notifier, observer, inboxes[id], &q.internalWg)
	}
	for i := 0; i < n; i++ {
		q.durable[i] = &durableSlot{}
		var node protocol.Node
		if restore == nil {
			node = proto.NewNode(i, allMemberIDs)
		} else {
			q.durable[i].save(states[i])
			var err error
			if node, err = restore(i, allMemberIDs, q.durable[i].load()); err != nil {
				cancel()
				return nil, fmt.Errorf("restore member %d: %w", i, err)
			}
		}
		q.members[i] = q.newMember(i, node)
	}
	switch {
	case proto.RestoreNode != nil:
		q.reviveNode = func(id int) (protocol.Node, error) {
			return proto.RestoreNode(id, allMemberIDs, q.durable[id].load())
		}
	case proto.FreshRevive:
		q.reviveNode = func(id int) (protocol.Node, error) {
			return proto.NewNode(id, allMemberIDs), nil
		}
	}
	return q, nil
}

// memberIDs returns the IDs of a cluster of n members.
func memberIDs(n int) []int {
	ids := make([]int, 0, n)
	for i := 0; i < n; i++ {
		ids = append(ids, i)
	}
	return ids
}

func (q *Quorum) Start() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.started = true
	logrus.Infof("Starting quorum with %d members", q.size)
	q.observer.OnEvent(Event{Type: EventQuorumStarted, Members: q.size, Protocol: q.protocol})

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
			q.observer.OnEvent(Event{Type: EventQuorumEnded, Members: q.size})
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

// ReviveMember starts the stopped member id again. Its node is restored from the state the
// member persisted when the protocol has RestoreNode, and is otherwise a fresh one. The
// member receives none of the messages that reached its inbox while it was stopped.
// ReviveMember returns false, having changed nothing, when the protocol allows no revive (it
// has neither RestoreNode nor FreshRevive), RestoreNode fails, id is unknown, the member is
// alive, Start has not run, or no member is alive, so also once the quorum has ended or been
// stopped.
func (q *Quorum) ReviveMember(id int) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	old, ok := q.members[id]
	if q.reviveNode == nil || !q.started || !ok || old.IsAlive() {
		return false
	}
	// The old goroutine may still be handling an event and reading the inbox. Once it has
	// returned, only the revived member reads the inbox, and no event of the old one can
	// follow. It never takes q.mu, so this wait ends.
	<-old.done
	// The old member persists nothing more, so its durable state is final. Restoring comes
	// before addRunning and the drain, so that a failure leaves everything as it was.
	node, err := q.reviveNode(id)
	if err != nil {
		logrus.Errorf("Member %d: Not revived: %v", id, err)
		return false
	}
	if !q.addRunning() {
		return false
	}

	for drained := false; !drained; {
		select {
		case <-old.Inbox:
		default:
			drained = true
		}
	}
	m := q.newMember(id, node)
	q.members[id] = m
	logrus.Infof("Member %d: Revived.", id)
	q.observer.OnEvent(Event{Type: EventRevived, Member: id})
	go m.Run()
	return true
}

// addRunning counts one more running member in internalWg and returns true, or returns
// false when no member is alive. Start's monitor ends the quorum as soon as the count is
// zero, so the Add has to come before that. A member can halt by itself, but only under its
// own mu; while that is held and the member is alive, its Run has not returned, and the
// count includes it. The caller holds q.mu and has checked started.
func (q *Quorum) addRunning() bool {
	for _, m := range q.members {
		m.mu.Lock()
		alive := m.IsAlive()
		if alive {
			q.internalWg.Add(1)
		}
		m.mu.Unlock()
		if alive {
			return true
		}
	}
	return false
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
	return q.size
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

// SplitVote runs the protocol's "split-vote" scenario, which makes two members time out
// together. It returns false, having changed nothing, when the protocol has no such
// scenario or the scenario finds no suitable pair.
func (q *Quorum) SplitVote() bool {
	return q.RunScenario("split-vote")
}

// RunScenario runs the protocol's named scenario: the scenario picks timers from the
// statuses of the members that are alive and have started, and each picked timer fires at
// once, in the order given. Every member stays locked from reading the statuses to the
// last firing, so either every firing is applied to the state the scenario saw or nothing
// changes, and no other event is handled between two firings. It returns false, having
// changed nothing, when the protocol has no scenario of that name or the scenario returns
// no firings.
func (q *Quorum) RunScenario(name string) bool {
	scenario := q.scenarios[name]
	if scenario == nil {
		return false
	}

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

	statuses := make([]protocol.Status, 0, len(ids))
	for _, id := range ids {
		m := q.members[id]
		if m.ctx.Err() != nil || !m.started {
			continue
		}
		// Node state is read directly: Status and Stop take m.mu themselves.
		statuses = append(statuses, m.node.Status())
	}

	firings, line := scenario(statuses, rand.Intn)
	if len(firings) == 0 {
		return false
	}
	logrus.Info(line)
	for _, f := range firings {
		m := q.members[f.Member]
		m.handleLocked(func() []protocol.Output { return m.node.OnTimer(f.Timer) })
	}
	return true
}
