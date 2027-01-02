// Package sim runs a quorum for a visual front end: it owns the cluster lifecycle,
// slows time down so elections are watchable, and forwards every event to a sink.
// Both the web server and the WebAssembly build drive the simulation through it.
package sim

import (
	"errors"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol/registry"
)

const (
	MinMembers = 1
	MaxMembers = 9

	// Range of the chosen factor (wall time divided by simulated time).
	MinTimeScale = 1
	MaxTimeScale = 20

	// restartDelay is how long a fully halted cluster stays on screen, in unscaled time.
	restartDelay = 2 * time.Second

	// Simulated one-way message latency, in unscaled time. A round trip stays well under
	// the 500ms heartbeat interval and the 1500ms minimum election timeout.
	minLatency = 180 * time.Millisecond
	maxLatency = 260 * time.Millisecond

	// Automatic slow motion: for electionSlowWindow of simulated time after the latest
	// election_started, the clock runs electionSlowdown times slower than the chosen factor.
	electionSlowdown   = 3
	electionSlowWindow = 600 * time.Millisecond
)

// Config sets up a Session.
type Config struct {
	Members int
	// TimeScale is the initial chosen factor: 3 means elections run three times slower.
	// It is clamped to 1-20; NaN is treated as 1.
	TimeScale float64
	// Protocol is the registry name of the protocol to run; empty means registry.Default.
	// An unknown name also runs the default, so a caller that wants to refuse or report
	// one checks it with registry.Lookup first.
	Protocol string
}

var (
	errNoCluster = errors.New("the simulation has no cluster yet")
	errClosed    = errors.New("the simulation is closed")
)

// restoreRequest asks run to replace the cluster with one restored from cp. run answers on
// reply, which has room for the answer, once the new cluster runs or could not be created.
type restoreRequest struct {
	cp    core.Checkpoint
	reply chan error
}

// Session keeps one quorum running and starts a fresh one when it ends or on request.
type Session struct {
	sink     func(core.Event)
	clock    *Clock             // Every timer, message delivery and restart delay of the session
	protocol *protocol.Protocol // What every cluster of the session runs; never written after New

	// mu guards the fields below. It is never held while a quorum or member lock is
	// acquired; the observer runs under a member lock and may take it.
	mu      sync.Mutex
	members int
	quorum  *core.Quorum
	closed  bool
	paused  bool
	scale   float64 // Chosen factor
	// Automatic slow motion: the switch, whether a slow window is open, and the window's
	// end in simulated time. window is the clock timer that ends it; run receives from it.
	autoSlow   bool
	windowOpen bool
	windowEnd  time.Time
	window     core.ITimer

	restart chan int // New member count
	restore chan restoreRequest
	started bool
	done    chan struct{}
	stopped chan struct{}
}

// New creates a Session. sink receives events from many goroutines and must not block.
func New(cfg Config, sink func(core.Event)) *Session {
	scale := clampTimeScale(cfg.TimeScale)
	clock := NewClock(scale)
	window := clock.NewTimer(electionSlowWindow)
	window.Stop() // Pending only while a window is open
	proto, ok := registry.Lookup(cfg.Protocol)
	if !ok {
		proto, _ = registry.Lookup(registry.Default)
	}
	return &Session{
		sink:     sink,
		clock:    clock,
		protocol: proto,
		scale:    scale,
		autoSlow: true,
		window:   window,
		members:  clampMembers(cfg.Members),
		restart:  make(chan int, 1),
		restore:  make(chan restoreRequest),
		done:     make(chan struct{}),
		stopped:  make(chan struct{}),
	}
}

// Start runs the session in a new goroutine until Close. The first event the sink
// receives is a clock event with the state at that moment.
func (s *Session) Start() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.started || s.closed {
		return
	}
	s.started = true
	s.sink(s.clockEventLocked())
	go s.run()
}

// TimeScale reports the chosen factor.
func (s *Session) TimeScale() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scale
}

// Protocol reports the name of the protocol the session runs.
func (s *Session) Protocol() string {
	return s.protocol.Name
}

// Pause stops simulated time. While running it emits a clock event, also when the
// session is already paused.
func (s *Session) Pause() {
	s.changeClock(func() {
		s.paused = true
		s.clock.Pause()
	})
}

// Resume continues simulated time. While running it emits a clock event, also when the
// session is not paused.
func (s *Session) Resume() {
	s.changeClock(func() {
		s.paused = false
		s.clock.Resume()
	})
}

// SetTimeScale sets the chosen factor, clamped to [MinTimeScale, MaxTimeScale] with NaN
// treated as MinTimeScale. While paused it takes effect on resume. While running it emits
// a clock event, also when the factor does not change.
func (s *Session) SetTimeScale(scale float64) {
	scale = clampTimeScale(scale)
	s.changeClock(func() {
		s.scale = scale
		s.clock.SetFactor(s.factorLocked())
	})
}

// SetAutoSlow switches automatic slow motion during elections. Switching it on during an
// open window slows the rest of that window. Like Pause, it emits a clock event while
// running, nothing before Start, and does nothing once Close has begun.
func (s *Session) SetAutoSlow(enabled bool) {
	s.changeClock(func() {
		s.autoSlow = enabled
		s.clock.SetFactor(s.factorLocked())
	})
}

// changeClock applies change and announces the new state in one critical section of
// s.mu, so clock events reach the sink in the order the changes were applied. Before
// Start it emits nothing; once Close has begun it does nothing.
func (s *Session) changeClock(change func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	change()
	if s.started {
		s.sink(s.clockEventLocked())
	}
}

func (s *Session) clockEventLocked() core.Event {
	return core.Event{
		Type:      core.EventClock,
		Paused:    s.paused,
		TimeScale: s.scale,
		Factor:    s.factorLocked(),
		AutoSlow:  s.autoSlow,
	}
}

// factorLocked is the effective factor: the chosen factor, slowed down further while
// automatic slow motion is on and a window is open.
func (s *Session) factorLocked() float64 {
	if s.autoSlow && s.windowOpen {
		return s.scale * electionSlowdown
	}
	return s.scale
}

// setWindowLocked opens or closes the slow window. When that changes the effective factor
// it re-scales the clock and announces the new state, in the caller's critical section.
func (s *Session) setWindowLocked(open bool) {
	before := s.factorLocked()
	s.windowOpen = open
	if after := s.factorLocked(); after != before {
		s.clock.SetFactor(after)
		if s.started && !s.closed {
			s.sink(s.clockEventLocked())
		}
	}
}

// openWindow opens the slow window after an election_started, or extends an open one to
// electionSlowWindow after it. The end is stored before the timer is reset, so the
// timer's deadline is never earlier than the stored end.
func (s *Session) openWindow() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.windowEnd = s.clock.Now().Add(electionSlowWindow)
	s.window.Reset(electionSlowWindow)
	s.setWindowLocked(true)
}

// endWindowIfDue closes the slow window when its end has been reached on the clock. A
// firing that belongs to an end that was extended since is ignored; the timer fires again.
func (s *Session) endWindowIfDue() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.windowOpen || s.clock.Now().Before(s.windowEnd) {
		return
	}
	s.setWindowLocked(false)
}

// cluster is one quorum of the session. Once it is being replaced, its shutdown events would
// only add noise, so retired silences it.
type cluster struct {
	*core.Quorum
	retired atomic.Bool
}

// newCluster creates a cluster that is not started yet: one restored from cp, or a fresh one
// of members members when cp is nil. Only a restore can fail.
func (s *Session) newCluster(members int, cp *core.Checkpoint) (*cluster, error) {
	c := &cluster{}
	opts := core.Options{
		Observer: core.ObserverFunc(func(e core.Event) {
			if c.retired.Load() {
				return
			}
			s.sink(e)
			if e.Type == core.EventElectionStarted {
				s.openWindow()
			}
		}),
		Latency:  s.latency,
		Protocol: s.protocol,
	}
	if cp == nil {
		c.Quorum = core.NewQuorumWithOptions(members, s.clock, opts)
		return c, nil
	}
	var err error
	c.Quorum, err = core.NewQuorumFromCheckpoint(*cp, s.clock, opts)
	return c, err
}

func (s *Session) run() {
	defer close(s.stopped)
	// Set while a restore is under way: the cluster to start next, in place of a fresh one,
	// and where to report that it runs.
	var restored *cluster
	var reply chan<- error
	for {
		s.mu.Lock()
		// A window of the replaced cluster ends here: its Stop has returned, so none of its
		// members can open another, and the clock event comes before the new quorum_started.
		s.window.Stop()
		s.setWindowLocked(false)
		q := restored
		if q == nil {
			q, _ = s.newCluster(s.members, nil)
		}
		s.members = q.Size()
		s.quorum = q.Quorum
		s.mu.Unlock()
		q.Start()
		if reply != nil {
			reply <- nil
		}
		restored, reply = nil, nil // The next cluster is fresh again

		quorumDone := q.Done()
		var ended core.ITimer
		var endedC <-chan time.Time
		stopEnded := func() {
			if ended != nil {
				ended.Stop()
			}
		}
	wait:
		for {
			select {
			case <-s.done:
				stopEnded()
				q.retired.Store(true)
				q.Stop()
				return
			case req := <-s.restore:
				// Created before the running cluster is touched, so a failure leaves it alone.
				next, err := s.newCluster(0, &req.cp)
				if err != nil {
					req.reply <- err
					continue
				}
				// A restart requested before this restore must not replace its cluster.
				select {
				case <-s.restart:
				default:
				}
				restored, reply = next, req.reply
				break wait
			case n := <-s.restart:
				s.mu.Lock()
				s.members = n
				s.mu.Unlock()
				break wait
			case <-quorumDone:
				// Every member stopped: keep the halted cluster on screen, then start over.
				quorumDone = nil
				ended = s.clock.NewTimer(restartDelay)
				endedC = ended.C()
			case <-endedC:
				break wait
			case <-s.window.C():
				s.endWindowIfDue()
			}
		}
		stopEnded()
		q.retired.Store(true)
		q.Stop()
	}
}

// latency picks a message delay in simulated time; the clock stretches it like every
// other timer so that messages fly slowly enough to follow. Events report it, like
// election timeouts, in simulated milliseconds.
func (s *Session) latency() time.Duration {
	return minLatency + time.Duration(rand.Int63n(int64(maxLatency-minLatency)))
}

// Kill stops one member, as the CLI's kill command does.
func (s *Session) Kill(id int) {
	s.mu.Lock()
	q := s.quorum
	s.mu.Unlock()
	if q != nil {
		q.KillMember(id)
	}
}

// Revive starts a stopped member again, from its persisted state when the protocol restores
// one and with fresh state otherwise (core.Quorum.ReviveMember). It works while paused: the
// member's timers wait for Resume. It does nothing before the first cluster exists, when the
// protocol does not allow it, or when the member cannot be revived.
func (s *Session) Revive(id int) {
	s.mu.Lock()
	q := s.quorum
	s.mu.Unlock()
	if q != nil {
		q.ReviveMember(id)
	}
}

// SplitVote makes two members of the current cluster time out together, so both become
// candidates for the same term (core.Quorum.SplitVote). It works while paused: both start
// at once and their vote requests wait in flight until Resume. It does nothing before the
// first cluster exists or when no two members can be paired.
func (s *Session) SplitVote() {
	s.mu.Lock()
	q := s.quorum
	s.mu.Unlock()
	if q != nil {
		q.SplitVote()
	}
}

// Restart replaces the cluster with a fresh one of members members; 0 keeps the current size.
func (s *Session) Restart(members int) {
	s.mu.Lock()
	if members == 0 {
		members = s.members
	}
	s.mu.Unlock()
	members = clampMembers(members)

	// Keep only the latest request if one is already pending.
	select {
	case <-s.restart:
	default:
	}
	select {
	case s.restart <- members:
	default:
	}
}

// Checkpoint returns the durable state of the current cluster (core.Quorum.Checkpoint), for
// Restore. It returns an error before the first cluster exists, once Close has begun, and
// when the protocol keeps no durable state.
func (s *Session) Checkpoint() (core.Checkpoint, error) {
	s.mu.Lock()
	q, closed := s.quorum, s.closed
	s.mu.Unlock()
	if closed {
		return core.Checkpoint{}, errClosed
	}
	if q == nil {
		return core.Checkpoint{}, errNoCluster
	}
	return q.Checkpoint()
}

// Restore replaces the cluster with one of cp.Members members that start from the states in
// cp, and returns once it runs. Like Restart it keeps the clock's state and ends a slow
// window. A later restart, requested or automatic, starts a fresh cluster. Restore returns
// an error, having changed nothing, before Start, once Close has begun, and when cp is not
// valid for the session's protocol and member limits; it also returns one when Close
// overtakes it. The sink must not call it: it waits for events to be delivered.
func (s *Session) Restore(cp core.Checkpoint) error {
	s.mu.Lock()
	started, closed := s.started, s.closed
	s.mu.Unlock()
	if closed {
		return errClosed
	}
	if !started {
		return errNoCluster
	}
	if err := core.ValidateCheckpoint(s.protocol, cp, MinMembers, MaxMembers); err != nil {
		return err
	}

	req := restoreRequest{cp: cp, reply: make(chan error, 1)}
	select {
	case s.restore <- req:
	case <-s.done:
		return errClosed
	}
	select {
	case err := <-req.reply:
		return err
	case <-s.stopped:
		return errClosed
	}
}

// Snapshot describes the running cluster: a quorum_started event, one status event per
// member, and a clock event last. Before the first cluster exists it is the clock event
// alone. The quorum and the clock state are read together; the member statuses after.
func (s *Session) Snapshot() []core.Event {
	s.mu.Lock()
	q := s.quorum
	clock := s.clockEventLocked()
	s.mu.Unlock()
	if q == nil {
		return []core.Event{clock}
	}
	out := append([]core.Event{{Type: core.EventQuorumStarted, Members: q.Size(), Protocol: s.protocol.Name}}, q.Snapshot()...)
	return append(out, clock)
}

// Close stops the cluster, waits for the session goroutine to exit, then stops the clock.
func (s *Session) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	started := s.started
	s.mu.Unlock()
	close(s.done)
	if started {
		<-s.stopped
	}
	// Last step: drop in-flight messages of the stopped cluster and every pending timer.
	s.clock.Stop()
}

func clampTimeScale(scale float64) float64 {
	if !(scale >= MinTimeScale) { // Also catches NaN
		return MinTimeScale
	}
	if scale > MaxTimeScale {
		return MaxTimeScale
	}
	return scale
}

func clampMembers(n int) int {
	if n < MinMembers {
		return MinMembers
	}
	if n > MaxMembers {
		return MaxMembers
	}
	return n
}
