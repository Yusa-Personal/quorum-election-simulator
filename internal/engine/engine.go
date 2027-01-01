// Package engine runs a protocol.Node per member on a single thread in virtual time, so
// that the same Config always gives the same Trace. It imports only internal/protocol,
// starts no goroutine and never reads the wall clock.
//
// Everything that happens is an event in one queue, ordered by its virtual time and then
// by the order it was queued: first stops, then revives, then the start of each
// member in ascending ID order, then what the nodes' outputs cause. All random values
// come from one PCG source made from the seed, drawn in the order the events run.
//
// Timers follow the rules in the package comment of internal/protocol. A periodic timer
// is armed again just before its OnTimer call, so a cancel or a new set in that call wins.
package engine

import (
	"bytes"
	"container/heap"
	"errors"
	"fmt"
	"math/rand/v2"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// Stop crashes a member at a virtual time.
type Stop struct {
	AtMs   int64
	Member int
}

// Revive restarts a stopped member when the protocol supports it.
type Revive struct {
	AtMs   int64
	Member int
}

// Config is the whole input of a run. All times are virtual milliseconds from 0.
type Config struct {
	Protocol *protocol.Protocol
	// Members is the number of members; their IDs are 0 to Members-1.
	Members int
	Seed    uint64
	// A message takes a one-way latency from [LatencyMinMs, LatencyMaxMs). Equal bounds
	// give a fixed latency, which draws no random value.
	LatencyMinMs int64
	LatencyMaxMs int64
	// EndMs ends the run. Events due at EndMs still run; later ones do not.
	EndMs   int64
	Stops   []Stop
	Revives []Revive
}

func (c Config) validate() error {
	switch {
	case c.Protocol == nil:
		return errors.New("engine: no protocol")
	case c.Members < 1:
		return fmt.Errorf("engine: %d members, want at least 1", c.Members)
	case c.LatencyMinMs < 0 || c.LatencyMaxMs < c.LatencyMinMs:
		return fmt.Errorf("engine: invalid latency range [%d, %d)", c.LatencyMinMs, c.LatencyMaxMs)
	case c.EndMs < 0:
		return fmt.Errorf("engine: negative end time %d", c.EndMs)
	}
	for _, s := range c.Stops {
		if s.AtMs < 0 || s.Member < 0 || s.Member >= c.Members {
			return fmt.Errorf("engine: invalid stop of member %d at %d ms", s.Member, s.AtMs)
		}
	}
	for _, v := range c.Revives {
		if v.AtMs < 0 || v.Member < 0 || v.Member >= c.Members {
			return fmt.Errorf("engine: invalid revive of member %d at %d ms", v.Member, v.AtMs)
		}
	}
	for _, spec := range c.Protocol.Timers {
		// A periodic timer without a positive interval would fire forever at one instant.
		if spec.MinMs < 0 || spec.Periodic && spec.MinMs == 0 {
			return fmt.Errorf("engine: timer %q has an invalid duration of %d ms", spec.Name, spec.MinMs)
		}
	}
	return nil
}

type eventKind int

const (
	eventStop eventKind = iota
	eventRevive
	eventStart
	eventMessage
	eventTimer
)

type event struct {
	at     int64
	seq    uint64 // The order in which events were queued
	kind   eventKind
	member int

	msg   protocol.Message // eventMessage
	timer int              // eventTimer: index into the protocol's timers
	set   uint64           // eventTimer: the arming that queued it
}

type eventQueue []event

func (q eventQueue) Len() int { return len(q) }
func (q eventQueue) Less(i, j int) bool {
	if q[i].at != q[j].at {
		return q[i].at < q[j].at
	}
	return q[i].seq < q[j].seq
}
func (q eventQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *eventQueue) Push(x any)   { *q = append(*q, x.(event)) }
func (q *eventQueue) Pop() any {
	old := *q
	last := len(old) - 1
	e := old[last]
	old[last] = event{}
	*q = old[:last]
	return e
}

// timerState is one timer of a member. set counts its armings: a queued fire of an
// earlier arming is stale.
type timerState struct {
	armed bool
	set   uint64
}

type member struct {
	id        int
	node      protocol.Node
	timers    []timerState // One per timer of the protocol, in its order
	status    protocol.Status
	stopped   bool
	started   bool
	persisted []byte
}

type runner struct {
	cfg     Config
	rng     *rand.Rand
	now     int64
	queue   eventQueue
	seq     uint64
	members []*member
	trace   Trace
}

// Run runs cfg to its end time, or until nothing is left to happen, and returns what
// happened. It returns an error for an invalid cfg or a RestoreNode failure. It panics when a node names a
// timer that its protocol does not declare.
func Run(cfg Config) (Trace, error) {
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	r := &runner{cfg: cfg, rng: rand.New(rand.NewPCG(cfg.Seed, 0))}
	for _, s := range cfg.Stops {
		r.push(event{at: s.AtMs, kind: eventStop, member: s.Member})
	}
	for _, v := range cfg.Revives {
		r.push(event{at: v.AtMs, kind: eventRevive, member: v.Member})
	}
	for id := 0; id < cfg.Members; id++ {
		ids := make([]int, cfg.Members)
		for i := range ids {
			ids[i] = i
		}
		node := cfg.Protocol.NewNode(id, ids)
		r.members = append(r.members, &member{
			id:     id,
			node:   node,
			timers: make([]timerState, len(cfg.Protocol.Timers)),
			status: node.Status(),
		})
		r.push(event{kind: eventStart, member: id})
	}

	for len(r.queue) > 0 {
		e := heap.Pop(&r.queue).(event)
		if e.at > cfg.EndMs {
			break
		}
		r.now = e.at
		if err := r.handle(e); err != nil {
			return nil, err
		}
	}
	return r.trace, nil
}

func (r *runner) push(e event) {
	e.seq = r.seq
	r.seq++
	heap.Push(&r.queue, e)
}

// draw returns a value from [lo, hi), or lo without drawing when hi is not above lo.
func (r *runner) draw(lo, hi int64) int64 {
	if hi <= lo {
		return lo
	}
	return lo + r.rng.Int64N(hi-lo)
}

// record adds rec to the trace as something that happened to m now.
func (r *runner) record(m *member, rec Record) {
	rec.AtMs, rec.Member = r.now, m.id
	r.trace = append(r.trace, rec)
}

func (r *runner) revive(m *member) error {
	p := r.cfg.Protocol
	if !m.stopped || (p.RestoreNode == nil && !p.FreshRevive) {
		return nil
	}
	ids := make([]int, len(r.members))
	for i := range ids {
		ids[i] = i
	}
	if p.RestoreNode != nil {
		node, err := p.RestoreNode(m.id, ids, bytes.Clone(m.persisted))
		if err != nil {
			return fmt.Errorf("engine: restore member %d: %w", m.id, err)
		}
		m.node = node
	} else {
		m.node = p.NewNode(m.id, ids)
	}
	m.stopped, m.started = false, true
	for i := range m.timers {
		m.timers[i].armed = false
		m.timers[i].set++
	}
	r.record(m, Record{Kind: Revived})
	r.updateStatus(m)
	r.apply(m, m.node.Start())
	return nil
}

func (r *runner) handle(e event) error {
	// A message to a member that does not exist is lost.
	if e.member < 0 || e.member >= len(r.members) {
		return nil
	}
	m := r.members[e.member]
	if e.kind == eventRevive {
		return r.revive(m)
	}
	if m.stopped {
		return nil
	}
	switch e.kind {
	case eventStop:
		r.stop(m)
	case eventStart:
		if m.started {
			return nil
		}
		m.started = true
		r.apply(m, m.node.Start())
	case eventMessage:
		r.apply(m, m.node.OnMessage(e.msg))
	case eventTimer:
		t := &m.timers[e.timer]
		if !t.armed || t.set != e.set {
			return nil
		}
		spec := r.cfg.Protocol.Timers[e.timer]
		if spec.Periodic {
			r.arm(m, e.timer)
		} else {
			t.armed = false
		}
		r.apply(m, m.node.OnTimer(spec.Name))
	}
	return nil
}

func (r *runner) stop(m *member) {
	m.stopped = true
	r.record(m, Record{Kind: Stopped})
}

// arm arms timer i of m, replacing an earlier arming, and returns the duration.
func (r *runner) arm(m *member, i int) int64 {
	spec := r.cfg.Protocol.Timers[i]
	t := &m.timers[i]
	t.armed = true
	t.set++
	d := r.draw(spec.MinMs, spec.MaxMs)
	r.push(event{at: r.now + d, kind: eventTimer, member: m.id, timer: i, set: t.set})
	return d
}

func (r *runner) timerIndex(name protocol.TimerName) int {
	for i, spec := range r.cfg.Protocol.Timers {
		if spec.Name == name {
			return i
		}
	}
	panic(fmt.Sprintf("engine: unknown timer %q", name))
}

// apply executes outs in order, up to a Halt, and then records a change of status.
func (r *runner) apply(m *member, outs []protocol.Output) {
	for _, out := range outs {
		if m.stopped {
			break
		}
		switch o := out.(type) {
		case protocol.Persist:
			m.persisted = bytes.Clone(o.State)
			r.record(m, Record{Kind: Persisted, State: bytes.Clone(o.State)})
		case protocol.Send:
			r.send(m, o.Msg)
		case protocol.SetTimer:
			d := r.arm(m, r.timerIndex(o.Name))
			r.record(m, Record{Kind: TimerSet, Timer: o.Name, DurationMs: d})
		case protocol.CancelTimer:
			i := r.timerIndex(o.Name)
			// As the live runtime does, report a cancel of the Countdown timer always.
			if m.timers[i].armed || r.cfg.Protocol.Timers[i].Countdown {
				r.record(m, Record{Kind: TimerCancelled, Timer: o.Name})
			}
			m.timers[i].armed = false
		case protocol.Notify:
			r.record(m, Record{Kind: Notified, Notify: o})
		case protocol.Halt:
			r.stop(m)
		}
	}
	r.updateStatus(m)
}
func (r *runner) updateStatus(m *member) {
	if s := m.node.Status(); s != m.status {
		m.status = s
		r.record(m, Record{Kind: StatusChanged, Status: s})
	}
}

func (r *runner) send(m *member, msg protocol.Message) {
	d := r.draw(r.cfg.LatencyMinMs, r.cfg.LatencyMaxMs)
	rec := Record{Kind: MessageSent, Message: msg, DurationMs: d}
	if describe := r.cfg.Protocol.DescribeMessage; describe != nil {
		rec.Info = describe(msg)
	}
	r.record(m, rec)
	r.push(event{at: r.now + d, kind: eventMessage, member: msg.To, msg: msg})
}
