package engine

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

var update = flag.Bool("update", false, "rewrite the golden trace")

// raftConfig is a Raft run with the latency range of the visualizer.
func raftConfig(members int, seed uint64, stops ...Stop) Config {
	return Config{
		Protocol: raft.Protocol(), Members: members, Seed: seed,
		LatencyMinMs: 180, LatencyMaxMs: 260, EndMs: 20000, Stops: stops,
	}
}

func TestSameInputGivesSameTrace(t *testing.T) {
	encode := func(seed uint64) []byte {
		return mustRun(t, raftConfig(5, seed, Stop{AtMs: 6000, Member: 2})).Encode()
	}
	one := encode(1)
	if !bytes.Equal(one, encode(1)) {
		t.Error("two runs with seed 1 gave different traces")
	}
	if bytes.Equal(one, encode(2)) {
		t.Error("seeds 1 and 2 gave the same trace")
	}
}

// TestGoldenTrace pins the trace of one input across versions and platforms. After an
// intended change, run: go test ./internal/engine -run TestGoldenTrace -update
func TestGoldenTrace(t *testing.T) {
	const path = "testdata/raft_3_members.golden"
	cfg := raftConfig(3, 1, Stop{AtMs: 4000, Member: 0})
	cfg.EndMs = 8000
	checkGolden(t, path, mustRun(t, cfg))
}

// checkGolden compares trace with the golden file at path, which -update rewrites first.
func checkGolden(t *testing.T, path string, trace Trace) {
	t.Helper()
	got := trace.Encode()
	if *update {
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Equal(got, want) {
		return
	}
	g, w := bytes.Split(got, []byte("\n")), bytes.Split(want, []byte("\n"))
	for i := 0; i < len(g) && i < len(w); i++ {
		if !bytes.Equal(g[i], w[i]) {
			t.Fatalf("line %d differs from %s:\n got %s\nwant %s", i+1, path, g[i], w[i])
		}
	}
	t.Fatalf("%d lines, %s has %d", len(g), path, len(w))
}

// leaders returns the records in which a member becomes leader or, as leader, changes
// its status otherwise.
func leaders(trace Trace) []Record {
	var res []Record
	for _, r := range trace {
		if r.Kind == StatusChanged && r.Status.Role == raft.Leader.String() {
			res = append(res, r)
		}
	}
	return res
}

// checkOneLeaderPerTerm returns an error when two members lead in the same term.
func checkOneLeaderPerTerm(trace Trace) error {
	byTerm := map[int]int{}
	for _, r := range leaders(trace) {
		if first, ok := byTerm[r.Status.Term]; ok && first != r.Member {
			return fmt.Errorf("term %d has two leaders, members %d and %d (at %d ms)", r.Status.Term, first, r.Member, r.AtMs)
		}
		byTerm[r.Status.Term] = r.Member
	}
	return nil
}

func TestRaftElectsAtMostOneLeaderPerTerm(t *testing.T) {
	const seeds = 1000
	for _, n := range []int{3, 5, 7} {
		t.Run(fmt.Sprintf("%d members", n), func(t *testing.T) {
			run := func(seed uint64, stops ...Stop) Trace {
				trace := mustRun(t, raftConfig(n, seed, stops...))
				if err := checkOneLeaderPerTerm(trace); err != nil {
					t.Fatalf("members %d, seed %d, stops %+v: %v", n, seed, stops, err)
				}
				return trace
			}
			reelected, example := 0, ""
			for seed := uint64(0); seed < seeds; seed++ {
				first := leaders(run(seed))
				if len(first) == 0 {
					example = fmt.Sprintf("members %d, seed %d, no stop", n, seed)
					continue
				}
				stop := Stop{AtMs: first[0].AtMs + 1000, Member: first[0].Member}
				again := false
				for _, r := range leaders(run(seed, stop)) {
					if r.AtMs >= stop.AtMs && r.Member != stop.Member {
						again = true
						break
					}
				}
				if again {
					reelected++
				} else {
					example = fmt.Sprintf("members %d, seed %d, stop %+v", n, seed, stop)
				}
			}
			t.Logf("%d of %d seeds elected another leader after the stop", reelected, seeds)
			if reelected*10 < seeds*9 {
				t.Errorf("only %d of %d seeds elected another leader after the stop, want at least 90%%; one without: %s", reelected, seeds, example)
			}
		})
	}
}

// doubleVoter is an election without Raft's rule of one vote per term: every member asks
// for votes in term 1 at the same time, and grants every request.
type doubleVoter struct {
	id, members, votes int
	leader             bool
}

func (d *doubleVoter) Start() []protocol.Output {
	d.votes = 1
	var outs []protocol.Output
	for to := 0; to < d.members; to++ {
		if to != d.id {
			outs = append(outs, send(d.id, to, "ask"))
		}
	}
	return outs
}

func (d *doubleVoter) OnMessage(msg protocol.Message) []protocol.Output {
	if msg.Type == "ask" {
		return []protocol.Output{send(d.id, msg.From, "vote")}
	}
	d.votes++
	d.leader = d.votes > d.members/2
	return nil
}

func (d *doubleVoter) OnTimer(protocol.TimerName) []protocol.Output { return nil }

func (d *doubleVoter) Status() protocol.Status {
	s := protocol.Status{ID: d.id, Role: raft.Candidate.String(), Term: 1}
	if d.leader {
		s.Role = raft.Leader.String()
	}
	return s
}

func TestLeaderCheckReportsDoubleVoting(t *testing.T) {
	cfg := raftConfig(3, 1)
	cfg.Protocol = &protocol.Protocol{Name: "double-voter", NewNode: func(id int, members []int) protocol.Node {
		return &doubleVoter{id: id, members: len(members)}
	}}
	if err := checkOneLeaderPerTerm(mustRun(t, cfg)); err == nil {
		t.Fatal("no violation reported for members that vote more than once in a term")
	}
}
