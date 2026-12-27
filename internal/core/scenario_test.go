package core

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
	"github.com/sirupsen/logrus"
	logrustest "github.com/sirupsen/logrus/hooks/test"
)

// startStub starts an n-member quorum of stubNodes with the given scenarios on a mock
// clock that never moves, and waits until every member has started.
func startStub(t *testing.T, n int, scenarios map[string]protocol.Scenario) (*Quorum, *recordingObserver) {
	t.Helper()
	obs := &recordingObserver{}
	proto := stubProtocol(protocol.TimerSpec{Name: "tick", MinMs: 100, MaxMs: 100})
	proto.Scenarios = scenarios
	q := NewQuorumWithOptions(n, NewMockTimer(time.Now()), Options{Observer: obs, Protocol: proto})
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, n, "initial status", isEventType(EventStatus))
	return q, obs
}

// checkNoScenario checks that RunScenario(name) returns false and emits no event.
func checkNoScenario(t *testing.T, q *Quorum, obs *recordingObserver, name string) {
	t.Helper()
	from := obs.len()
	if q.RunScenario(name) {
		t.Errorf("RunScenario(%q) = true, want false", name)
	}
	time.Sleep(50 * time.Millisecond)
	if got := obs.since(from); len(got) != 0 {
		t.Errorf("events after RunScenario(%q): %+v, want none", name, got)
	}
}

func TestRunScenarioWithoutScenarios(t *testing.T) {
	q, obs := startStub(t, 2, nil)
	checkNoScenario(t, q, obs, "split-vote")
}

func TestRunScenarioUnknownName(t *testing.T) {
	q, obs, _ := startSplitQuorum(t, 3)
	checkNoScenario(t, q, obs, "no-such-scenario")
}

// A scenario sees only the members that are alive, in ascending ID order, and its firings
// are applied in the order it returned them.
func TestRunScenarioAppliesFirings(t *testing.T) {
	var seen []int
	q, obs := startStub(t, 4, map[string]protocol.Scenario{
		"both": func(statuses []protocol.Status, _ func(int) int) ([]protocol.Firing, string) {
			for _, s := range statuses {
				seen = append(seen, s.ID)
			}
			return []protocol.Firing{{Member: 3, Timer: "tick"}, {Member: 0, Timer: "tick"}}, "both"
		},
	})
	q.KillMember(1)
	from := obs.len()

	if !q.RunScenario("both") {
		t.Fatal("RunScenario() = false, want true")
	}
	if want := []int{0, 2, 3}; !reflect.DeepEqual(seen, want) {
		t.Errorf("scenario saw members %v, want %v", seen, want)
	}
	var senders []int
	for _, e := range obs.matching(from, isEventType(EventMessage)) {
		senders = append(senders, e.Member)
	}
	if want := []int{3, 0}; !reflect.DeepEqual(senders, want) {
		t.Errorf("members fired in order %v, want %v", senders, want)
	}
}

// Members that have not started are not passed to the scenario.
func TestRunScenarioBeforeStart(t *testing.T) {
	proto := stubProtocol(protocol.TimerSpec{Name: "tick", MinMs: 100, MaxMs: 100})
	seen := -1
	proto.Scenarios = map[string]protocol.Scenario{
		"count": func(statuses []protocol.Status, _ func(int) int) ([]protocol.Firing, string) {
			seen = len(statuses)
			return nil, ""
		},
	}
	q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Protocol: proto})
	defer q.Stop()
	if q.RunScenario("count") {
		t.Error("RunScenario() = true, want false")
	}
	if seen != 0 {
		t.Errorf("scenario saw %d members, want 0", seen)
	}
}

// A split vote logs one line at Info, before the elections it starts; a call that finds no
// pair logs nothing.
func TestSplitVoteLogLine(t *testing.T) {
	logLines(t) // Sets the Info level and restores level and hooks after the test
	hook := &logrustest.Hook{}
	logrus.AddHook(hook)
	// lines returns the split vote and election lines logged so far.
	lines := func() []string {
		var got []string
		for _, e := range hook.AllEntries() {
			if strings.HasPrefix(e.Message, "Split vote") || strings.Contains(e.Message, "Starting election") {
				got = append(got, e.Level.String()+": "+e.Message)
			}
		}
		return got
	}

	q, obs, _ := startSplitQuorum(t, 3)
	q.KillMember(1)
	from := obs.len()
	if !q.SplitVote() {
		t.Fatal("SplitVote() = false, want true")
	}
	started := obs.matching(from, isEventType(EventElectionStarted))
	a, b := checkPair(t, started)
	want := []string{
		fmt.Sprintf("info: Split vote: members %d and %d time out together at term 0", a, b),
		fmt.Sprintf("info: Member %d: Starting election for term 1 (Failures: 1)", a),
		fmt.Sprintf("info: Member %d: Starting election for term 1 (Failures: 1)", b),
	}
	if a != 0 || b != 2 {
		t.Errorf("candidates %d and %d, want 0 and 2", a, b)
	}
	if got := lines(); !reflect.DeepEqual(got, want) {
		t.Errorf("logged:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	q.KillMember(2)
	if q.SplitVote() {
		t.Error("SplitVote() with one live member = true, want false")
	}
	if got := lines(); len(got) != len(want) {
		t.Errorf("a split vote without a pair logged:\n%s", strings.Join(got[len(want):], "\n"))
	}
}
