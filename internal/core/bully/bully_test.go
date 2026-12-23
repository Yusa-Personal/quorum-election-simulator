package bully

import (
	"reflect"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

func members(n int) []int {
	ms := make([]int, n)
	for i := range ms {
		ms[i] = i
	}
	return ms
}

var allowedEvents = map[string]bool{eventElectionStarted: true, eventBecameLeader: true, eventBecameFollower: true}

// checkOutputs fails the test on a Halt or on a Notify outside the three events.
func checkOutputs(t *testing.T, outs []protocol.Output) {
	t.Helper()
	for _, out := range outs {
		switch o := out.(type) {
		case protocol.Halt:
			t.Fatalf("output Halt in %+v", outs)
		case protocol.Notify:
			if !allowedEvents[o.Event] {
				t.Fatalf("Notify event %q in %+v", o.Event, outs)
			}
		}
	}
}

// cluster runs nodes without goroutines: it tracks which timers each node has armed
// and delivers queued messages in order, dropping those to stopped members.
type cluster struct {
	t       *testing.T
	nodes   map[int]*Node
	alive   map[int]bool
	armed   map[int]map[protocol.TimerName]bool
	queue   []protocol.Message
	notices map[int][]string
}

func newCluster(t *testing.T, n int) *cluster {
	c := &cluster{t: t, nodes: map[int]*Node{}, alive: map[int]bool{}, armed: map[int]map[protocol.TimerName]bool{}, notices: map[int][]string{}}
	for _, id := range members(n) {
		c.nodes[id] = NewNode(id, members(n))
		c.alive[id] = true
		c.armed[id] = map[protocol.TimerName]bool{}
		c.apply(id, c.nodes[id].Start())
	}
	return c
}

func (c *cluster) apply(id int, outs []protocol.Output) {
	c.t.Helper()
	checkOutputs(c.t, outs)
	for _, out := range outs {
		switch o := out.(type) {
		case protocol.Send:
			c.queue = append(c.queue, o.Msg)
		case protocol.SetTimer:
			c.armed[id][o.Name] = true
		case protocol.CancelTimer:
			c.armed[id][o.Name] = false
		case protocol.Notify:
			c.notices[id] = append(c.notices[id], o.Event)
		}
	}
}

// fire fires an armed timer; a one-shot timer is disarmed first, as the runtime does.
func (c *cluster) fire(id int, name protocol.TimerName) {
	c.t.Helper()
	if !c.armed[id][name] {
		c.t.Fatalf("member %d: timer %s is not armed", id, name)
	}
	if name != TimerHeartbeat {
		c.armed[id][name] = false
	}
	c.apply(id, c.nodes[id].OnTimer(name))
}

// deliver delivers every queued message, including those sent while delivering.
func (c *cluster) deliver() {
	c.t.Helper()
	for len(c.queue) > 0 {
		msg := c.queue[0]
		c.queue = c.queue[1:]
		if c.alive[msg.To] {
			c.apply(msg.To, c.nodes[msg.To].OnMessage(msg))
		}
	}
}

func (c *cluster) status(id int) protocol.Status { return c.nodes[id].Status() }

func TestHighestBecomesCoordinatorWithAllAlive(t *testing.T) {
	c := newCluster(t, 5)
	// Member 1 times out. Each member above it answers and runs its own election;
	// 4 has no higher member, so it becomes coordinator at once and announces itself.
	c.fire(1, TimerLeaderTimeout)
	c.deliver()
	for _, id := range members(5) {
		s := c.status(id)
		wantRole := RoleFollower
		if id == 4 {
			wantRole = RoleLeader
		}
		if s.Role != wantRole || s.LeaderID != 4 || s.Term != 0 || s.Halted {
			t.Errorf("member %d: status %+v, want %s following 4", id, s, wantRole)
		}
		if id != 4 && (c.armed[id][TimerAnswerWait] || c.armed[id][TimerCoordinatorWait] || !c.armed[id][TimerLeaderTimeout]) {
			t.Errorf("member %d: timers %v, want only leader-timeout", id, c.armed[id])
		}
	}
	if !c.armed[4][TimerHeartbeat] || c.armed[4][TimerLeaderTimeout] {
		t.Errorf("coordinator timers %v, want heartbeat and no leader-timeout", c.armed[4])
	}
}

func TestOneMemberBecomesCoordinatorOnFirstTimeout(t *testing.T) {
	c := newCluster(t, 1)
	if !c.armed[0][TimerLeaderTimeout] {
		t.Fatal("Start did not arm leader-timeout")
	}
	c.fire(0, TimerLeaderTimeout)
	if s := c.status(0); s.Role != RoleLeader || s.LeaderID != 0 {
		t.Fatalf("status %+v, want coordinator", s)
	}
	if len(c.queue) != 0 {
		t.Errorf("sent %+v to nobody", c.queue)
	}
	if !reflect.DeepEqual(c.notices[0], []string{eventElectionStarted, eventBecameLeader}) {
		t.Errorf("notices %v", c.notices[0])
	}
}

func TestStart(t *testing.T) {
	got := NewNode(2, members(3)).Start()
	want := []protocol.Output{protocol.SetTimer{Name: TimerLeaderTimeout}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Start = %+v, want %+v", got, want)
	}
	if s := NewNode(2, members(3)).Status(); s != (protocol.Status{ID: 2, Role: RoleFollower, LeaderID: -1}) {
		t.Errorf("initial status %+v", s)
	}
}

func msg(from, to int, typ protocol.MessageType) protocol.Message {
	return protocol.Message{From: from, To: to, Type: typ}
}

func send(from, to int, typ protocol.MessageType) protocol.Output {
	return protocol.Send{Msg: msg(from, to, typ)}
}

func sends(outs []protocol.Output) []protocol.Message {
	var res []protocol.Message
	for _, out := range outs {
		if s, ok := out.(protocol.Send); ok {
			res = append(res, s.Msg)
		}
	}
	return res
}

func has(outs []protocol.Output, want protocol.Output) bool {
	for _, out := range outs {
		if out == want {
			return true
		}
	}
	return false
}

func TestElectionFromLowerIDAnswersAndStartsElection(t *testing.T) {
	n := NewNode(2, members(4))
	outs := n.OnMessage(msg(0, 2, MsgElection))
	checkOutputs(t, outs)
	want := []protocol.Message{msg(2, 0, MsgAnswer), msg(2, 3, MsgElection)}
	if got := sends(outs); !reflect.DeepEqual(got, want) {
		t.Fatalf("sends %+v, want %+v", got, want)
	}
	if !has(outs, protocol.SetTimer{Name: TimerAnswerWait}) || n.Status().Role != RoleCandidate {
		t.Fatalf("outputs %+v, status %+v: want an election with answer-wait", outs, n.Status())
	}

	// Already electing: answer only.
	outs = n.OnMessage(msg(1, 2, MsgElection))
	if !reflect.DeepEqual(outs, []protocol.Output{send(2, 1, MsgAnswer)}) {
		t.Fatalf("electing member gives %+v, want only an answer", outs)
	}

	// From a higher ID: ignored.
	if outs := NewNode(1, members(3)).OnMessage(msg(2, 1, MsgElection)); outs != nil {
		t.Errorf("election from a higher ID gives %+v", outs)
	}
}

func TestCoordinatorAnswersElectionAndReannounces(t *testing.T) {
	n := NewNode(2, members(3))
	n.OnTimer(TimerLeaderTimeout) // highest: becomes coordinator at once
	if n.Status().Role != RoleLeader {
		t.Fatal("highest member did not become coordinator")
	}
	outs := n.OnMessage(msg(0, 2, MsgElection))
	want := []protocol.Output{send(2, 0, MsgAnswer), send(2, 0, MsgCoordinator)}
	if !reflect.DeepEqual(outs, want) {
		t.Fatalf("coordinator gives %+v, want %+v", outs, want)
	}
	if n.Status().Role != RoleLeader {
		t.Fatal("coordinator started an election")
	}
}

func TestAnswerCancelsAnswerWaitAndArmsCoordinatorWait(t *testing.T) {
	n := NewNode(0, members(3))
	n.OnTimer(TimerLeaderTimeout)
	outs := n.OnMessage(msg(2, 0, MsgAnswer))
	want := []protocol.Output{protocol.CancelTimer{Name: TimerAnswerWait}, protocol.SetTimer{Name: TimerCoordinatorWait}}
	if !reflect.DeepEqual(outs, want) {
		t.Fatalf("answer gives %+v, want %+v", outs, want)
	}
	// answer-wait expiring later does nothing; a second answer does nothing.
	if outs := n.OnTimer(TimerAnswerWait); outs != nil {
		t.Errorf("stale answer-wait gives %+v", outs)
	}
	if outs := n.OnMessage(msg(1, 0, MsgAnswer)); outs != nil {
		t.Errorf("second answer gives %+v", outs)
	}
}

func TestAnswerWaitExpiringMakesCoordinator(t *testing.T) {
	n := NewNode(1, members(3))
	n.OnTimer(TimerLeaderTimeout)
	outs := n.OnTimer(TimerAnswerWait)
	checkOutputs(t, outs)
	if s := n.Status(); s.Role != RoleLeader || s.LeaderID != 1 {
		t.Fatalf("status %+v, want coordinator", s)
	}
	want := []protocol.Message{msg(1, 0, MsgCoordinator), msg(1, 2, MsgCoordinator)}
	if got := sends(outs); !reflect.DeepEqual(got, want) {
		t.Fatalf("sends %+v, want coordinator to all others %+v", got, want)
	}
	if !has(outs, protocol.SetTimer{Name: TimerHeartbeat}) || !has(outs, protocol.Notify{Event: eventBecameLeader, Log: "Member 1: Became coordinator"}) {
		t.Errorf("outputs %+v lack heartbeat or became_leader", outs)
	}
}

func TestCoordinatorWaitExpiringRestartsElection(t *testing.T) {
	n := NewNode(0, members(3))
	n.OnTimer(TimerLeaderTimeout)
	n.OnMessage(msg(1, 0, MsgAnswer))
	outs := n.OnTimer(TimerCoordinatorWait)
	checkOutputs(t, outs)
	want := []protocol.Message{msg(0, 1, MsgElection), msg(0, 2, MsgElection)}
	if got := sends(outs); !reflect.DeepEqual(got, want) {
		t.Fatalf("sends %+v, want %+v", got, want)
	}
	if !has(outs, protocol.SetTimer{Name: TimerAnswerWait}) || n.Status().Role != RoleCandidate {
		t.Fatalf("outputs %+v: want a new election", outs)
	}
	// Awaiting an answer again: an answer moves on to coordinator-wait.
	if outs := n.OnMessage(msg(2, 0, MsgAnswer)); !has(outs, protocol.SetTimer{Name: TimerCoordinatorWait}) {
		t.Errorf("answer after the restart gives %+v", outs)
	}
}

func TestCoordinatorFromHigherIDMakesFollower(t *testing.T) {
	for _, setup := range []struct {
		name string
		prep func(n *Node)
	}{
		{"follower", func(n *Node) {}},
		{"candidate", func(n *Node) { n.OnTimer(TimerLeaderTimeout) }},
		{"candidate awaiting coordinator", func(n *Node) {
			n.OnTimer(TimerLeaderTimeout)
			n.OnMessage(msg(2, 1, MsgAnswer))
		}},
	} {
		n := NewNode(1, members(3))
		setup.prep(n)
		outs := n.OnMessage(msg(2, 1, MsgCoordinator))
		checkOutputs(t, outs)
		if s := n.Status(); s.Role != RoleFollower || s.LeaderID != 2 {
			t.Errorf("%s: status %+v, want follower of 2", setup.name, s)
		}
		if !has(outs, protocol.SetTimer{Name: TimerLeaderTimeout}) || len(sends(outs)) != 0 {
			t.Errorf("%s: outputs %+v", setup.name, outs)
		}
	}
}

func TestCoordinatorFromLowerIDStartsElection(t *testing.T) {
	n := NewNode(2, members(4))
	outs := n.OnMessage(msg(1, 2, MsgCoordinator))
	checkOutputs(t, outs)
	if n.Status().Role != RoleCandidate || !reflect.DeepEqual(sends(outs), []protocol.Message{msg(2, 3, MsgElection)}) {
		t.Fatalf("outputs %+v, status %+v: want an election", outs, n.Status())
	}

	// The highest member wins at once and announces itself.
	top := NewNode(3, members(4))
	outs = top.OnMessage(msg(1, 3, MsgCoordinator))
	if top.Status().Role != RoleLeader || len(sends(outs)) != 3 {
		t.Fatalf("highest member gives %+v, status %+v", outs, top.Status())
	}
}

func TestHeartbeatResetsLeaderTimeout(t *testing.T) {
	n := NewNode(0, members(3))
	n.OnMessage(msg(2, 0, MsgCoordinator))
	outs := n.OnMessage(msg(2, 0, MsgHeartbeat))
	if !reflect.DeepEqual(outs, []protocol.Output{protocol.SetTimer{Name: TimerLeaderTimeout}}) {
		t.Fatalf("heartbeat gives %+v, want a reset of leader-timeout", outs)
	}
	if s := n.Status(); s.Role != RoleFollower || s.LeaderID != 2 {
		t.Errorf("status %+v", s)
	}
}

func TestCoordinatorIgnoresLeaderTimeout(t *testing.T) {
	n := NewNode(2, members(3))
	n.OnTimer(TimerLeaderTimeout)
	if outs := n.OnTimer(TimerLeaderTimeout); outs != nil {
		t.Fatalf("coordinator gives %+v on leader-timeout", outs)
	}
	if n.Status().Role != RoleLeader {
		t.Fatal("coordinator lost its role")
	}
}

func TestCoordinatorSendsHeartbeats(t *testing.T) {
	n := NewNode(2, members(3))
	n.OnTimer(TimerLeaderTimeout)
	want := []protocol.Message{msg(2, 0, MsgHeartbeat), msg(2, 1, MsgHeartbeat)}
	if got := sends(n.OnTimer(TimerHeartbeat)); !reflect.DeepEqual(got, want) {
		t.Fatalf("heartbeat tick sends %+v, want %+v", got, want)
	}
	if outs := NewNode(0, members(3)).OnTimer(TimerHeartbeat); outs != nil {
		t.Errorf("follower heartbeat tick gives %+v", outs)
	}
}

func TestCoordinatorDeathTriggersNewElection(t *testing.T) {
	c := newCluster(t, 4)
	c.fire(3, TimerLeaderTimeout)
	c.deliver()
	c.alive[3] = false
	c.fire(0, TimerLeaderTimeout)
	c.deliver()
	c.fire(2, TimerAnswerWait)
	c.deliver()
	for _, id := range []int{0, 1, 2} {
		if s := c.status(id); s.LeaderID != 2 {
			t.Errorf("member %d: status %+v, want leader 2", id, s)
		}
	}
}

func TestDescribeMessageKindsAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, typ := range []protocol.MessageType{MsgElection, MsgAnswer, MsgCoordinator, MsgHeartbeat} {
		info := describeMessage(msg(0, 1, typ))
		if info.Kind == "" || seen[info.Kind] {
			t.Errorf("%s: kind %q is empty or repeated", typ, info.Kind)
		}
		seen[info.Kind] = true
	}
	if info := describeMessage(msg(0, 1, "Other")); info != (protocol.MessageInfo{}) {
		t.Errorf("unknown type gives %+v", info)
	}
}

func TestProtocolDescription(t *testing.T) {
	p := Protocol()
	want := []protocol.TimerSpec{
		{Name: "leader-timeout", MinMs: 1500, MaxMs: 3000, Countdown: true},
		{Name: "answer-wait", MinMs: 800, MaxMs: 800},
		{Name: "coordinator-wait", MinMs: 1500, MaxMs: 1500},
		{Name: "heartbeat", MinMs: 500, MaxMs: 500, Periodic: true},
	}
	if p.Name != "bully" || !reflect.DeepEqual(p.Timers, want) {
		t.Errorf("Protocol = %q %+v, want bully %+v", p.Name, p.Timers, want)
	}
	if p.NewNode == nil || p.DescribeMessage == nil {
		t.Fatal("NewNode and DescribeMessage must be set")
	}
	if s := p.NewNode(1, members(2)).Status(); s.ID != 1 || s.LeaderID != -1 {
		t.Errorf("NewNode status %+v", s)
	}
}
