package engine

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/core/bully"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

const (
	// crashWindowMs is the time from the start in which bullyCrashes stops members.
	crashWindowMs = 12000
	// settleMs is how long after the last crash a live member's status may still change.
	settleMs = 5000
	// quietMs is how long a run goes on after settleMs, so that a later change shows.
	quietMs = 10000
)

// lastStopMs is the time of the last of stops, or 0, the start, without any.
func lastStopMs(stops []Stop) int64 {
	var last int64
	for _, s := range stops {
		last = max(last, s.AtMs)
	}
	return last
}

// bullyConfig is a Bully run with the latency range of raftConfig.
func bullyConfig(members int, seed uint64, stops ...Stop) Config {
	cfg := raftConfig(members, seed, stops...)
	cfg.Protocol = bully.Protocol()
	cfg.EndMs = lastStopMs(stops) + settleMs + quietMs
	return cfg
}

// bullyCrashes stops a random subset of the members, from none to all but one, at random
// times within crashWindowMs. It draws from a stream of seed that the engine does not use.
func bullyCrashes(members int, seed uint64) []Stop {
	rng := rand.New(rand.NewPCG(seed, 1))
	var stops []Stop
	for _, id := range rng.Perm(members)[:rng.IntN(members)] {
		stops = append(stops, Stop{AtMs: rng.Int64N(crashWindowMs), Member: id})
	}
	return stops
}

// checkHighestLeads returns an error unless every member without a stop in cfg stays alive
// and settles within settleMs of the last stop on the highest of them as leader. Nobody
// may halt or leave term 0. It also returns the time from the last stop to the last change
// of a live member's status.
func checkHighestLeads(cfg Config, trace Trace) (int64, error) {
	stopped := map[int]bool{}
	for _, s := range cfg.Stops {
		stopped[s.Member] = true
	}
	var ids []int
	highest := -1
	for id := 0; id < cfg.Members; id++ {
		ids = append(ids, id)
		if !stopped[id] {
			highest = id
		}
	}
	// The trace holds only changes, so start from the status of a new node.
	last := make([]protocol.Status, cfg.Members)
	for _, id := range ids {
		last[id] = cfg.Protocol.NewNode(id, ids).Status()
	}
	lastStop := lastStopMs(cfg.Stops)
	var settled int64
	for _, r := range trace {
		if stopped[r.Member] {
			continue
		}
		switch r.Kind {
		case Stopped:
			return settled, fmt.Errorf("member %d halted at %d ms", r.Member, r.AtMs)
		case StatusChanged:
			last[r.Member] = r.Status
			settled = max(settled, r.AtMs-lastStop)
		}
	}
	for id, got := range last {
		if stopped[id] {
			continue
		}
		want := protocol.Status{ID: id, Role: bully.RoleFollower, LeaderID: highest}
		if id == highest {
			want.Role = bully.RoleLeader
		}
		if got != want {
			return settled, fmt.Errorf("member %d ends with status %+v, want %+v", id, got, want)
		}
	}
	if settled > settleMs {
		return settled, fmt.Errorf("a live member's status changed %d ms after the last stop, want at most %d ms", settled, settleMs)
	}
	return settled, nil
}

// stopsDuringElection counts the stops in trace at which a running member, the stopped one
// included, was a candidate.
func stopsDuringElection(trace Trace) int {
	n := 0
	electing := map[int]bool{}
	for _, r := range trace {
		switch r.Kind {
		case StatusChanged:
			electing[r.Member] = r.Status.Role == bully.RoleCandidate
		case Stopped:
			for _, e := range electing {
				if e {
					n++
					break
				}
			}
			delete(electing, r.Member)
		}
	}
	return n
}

func TestBullyHighestLiveMemberLeads(t *testing.T) {
	const seeds = 1000
	for _, n := range []int{1, 3, 5, 7} {
		t.Run(fmt.Sprintf("%d members", n), func(t *testing.T) {
			t.Parallel()
			var slowest int64
			run := func(seed uint64, stops ...Stop) Trace {
				cfg := bullyConfig(n, seed, stops...)
				trace := mustRun(t, cfg)
				settled, err := checkHighestLeads(cfg, trace)
				if err != nil {
					t.Fatalf("members %d, seed %d, stops %+v: %v", n, seed, stops, err)
				}
				slowest = max(slowest, settled)
				return trace
			}
			crashes, during := 0, 0
			for seed := uint64(0); seed < seeds; seed++ {
				run(seed)
				stops := bullyCrashes(n, seed)
				crashes += len(stops)
				during += stopsDuringElection(run(seed, stops...))
			}
			t.Logf("%d crashes, %d of them during an election; slowest settling %d ms", crashes, during, slowest)
			if n > 1 && during == 0 {
				t.Errorf("none of %d crashes fell during an election", crashes)
			}
		})
	}
}

// TestBullyGoldenTrace pins the trace of one run in which the coordinator crashes. After
// an intended change, run: go test ./internal/engine -run TestBullyGoldenTrace -update
func TestBullyGoldenTrace(t *testing.T) {
	cfg := bullyConfig(3, 1, Stop{AtMs: 4000, Member: 2})
	cfg.EndMs = 9000
	checkGolden(t, "testdata/bully_3_members.golden", mustRun(t, cfg))
}

// claimant names leader as the leader from its start, or from its timer "late" when the
// protocol declares one. It sends nothing.
type claimant struct {
	id, leader int
	late       bool
	claimed    bool
}

func (c *claimant) Start() []protocol.Output {
	if c.late {
		return []protocol.Output{set("late")}
	}
	c.claimed = true
	return nil
}

func (c *claimant) OnMessage(protocol.Message) []protocol.Output { return nil }

func (c *claimant) OnTimer(protocol.TimerName) []protocol.Output {
	c.claimed = true
	return nil
}

func (c *claimant) Status() protocol.Status {
	s := protocol.Status{ID: c.id, Role: bully.RoleFollower, LeaderID: -1}
	if c.claimed {
		s.LeaderID = c.leader
		if c.leader == c.id {
			s.Role = bully.RoleLeader
		}
	}
	return s
}

func TestHighestLeadsCheckReportsViolations(t *testing.T) {
	check := func(newNode func(id int, members []int) protocol.Node, timers ...protocol.TimerSpec) error {
		cfg := bullyConfig(3, 1)
		cfg.Protocol = &protocol.Protocol{Name: "claimant", Timers: timers, NewNode: newNode}
		_, err := checkHighestLeads(cfg, mustRun(t, cfg))
		return err
	}
	if err := check(func(id int, _ []int) protocol.Node {
		return &claimant{id: id, leader: id}
	}); err == nil {
		t.Error("no violation reported for members that each make themselves leader")
	}
	highest := func(late bool) func(int, []int) protocol.Node {
		return func(id int, members []int) protocol.Node {
			return &claimant{id: id, leader: len(members) - 1, late: late}
		}
	}
	if err := check(highest(true), fixed("late", settleMs+1)); err == nil {
		t.Errorf("no violation reported for members that settle after %d ms", settleMs+1)
	}
	// The same nodes in time are fine, so the check reported the delay.
	if err := check(highest(true), fixed("late", settleMs)); err != nil {
		t.Errorf("members that settle after %d ms: %v", settleMs, err)
	}
	if err := check(highest(false)); err != nil {
		t.Errorf("members that name the highest ID at once: %v", err)
	}
}
