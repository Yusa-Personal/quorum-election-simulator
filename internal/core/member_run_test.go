package core

import (
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
	"github.com/sirupsen/logrus"
	logrustest "github.com/sirupsen/logrus/hooks/test"
)

// The tests in this file pin what a whole Raft run shows: its events and its log lines.
// The expected values were recorded on the runtime that still executed raft's own outputs.

// fireTimer plays the named timer of member id firing after its deadline. The mock clock
// never moves, so no other timer fires.
func fireTimer(q *Quorum, id int, name protocol.TimerName) {
	m := q.members[id]
	m.fire(m.timerIndex(name), m.timer.Now().Add(time.Hour))
}

// startRun starts an n-member quorum on a mock clock that never moves, and checks that
// the initial events of each member are exactly one status and then one election_timer.
func startRun(t *testing.T, n int) (*Quorum, *recordingObserver) {
	t.Helper()
	obs := &recordingObserver{}
	q := NewQuorumWithOptions(n, NewMockTimer(time.Now()), Options{Observer: obs})
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, n, "initial election_timer", isEventType(EventElectionTimer))
	for id := 0; id < n; id++ {
		var got []EventType
		for _, e := range obs.matching(0, func(e Event) bool { return e.Type != EventQuorumStarted && e.Member == id }) {
			got = append(got, e.Type)
		}
		if want := []EventType{EventStatus, EventElectionTimer}; !reflect.DeepEqual(got, want) {
			t.Fatalf("member %d: initial events %v, want %v", id, got, want)
		}
	}
	return q, obs
}

// haltMember lets every election of member id fail until it halts, and waits for the
// quorum to end. The other members must have stopped.
func haltMember(t *testing.T, q *Quorum, obs *recordingObserver, id int) {
	t.Helper()
	for i := 0; i <= raft.MaxElectionFailures; i++ {
		fireTimer(q, id, raft.TimerElection)
	}
	obs.waitCount(t, 0, 1, "quorum_ended", isEventType(EventQuorumEnded))
}

// runThreeMembers drives a 3-member quorum through every kind of event a member emits:
// member 1 wins term 1, the others are killed, member 1 loses its quorum and then halts.
func runThreeMembers(t *testing.T) *recordingObserver {
	t.Helper()
	q, obs := startRun(t, 3)
	fireTimer(q, 1, raft.TimerElection)
	obs.waitCount(t, 0, 2, "heartbeat replies", func(e Event) bool { return e.Message == raft.KindHeartbeatReply })
	q.KillMember(0)
	q.KillMember(2)

	// A check passes while it still counts the replies to the first heartbeats.
	for i := 0; i < 5 && len(obs.matching(0, isEventType(EventLostQuorum))) == 0; i++ {
		fireTimer(q, 1, raft.TimerQuorumCheck)
	}
	haltMember(t, q, obs, 1)
	return obs
}

func TestRaftRunEvents(t *testing.T) {
	obs := runThreeMembers(t)

	// The fields that carry a non-zero value in at least one event, per event type and,
	// for messages, per message kind.
	seen := map[string]map[string]bool{}
	for _, e := range obs.since(0) {
		key := string(e.Type)
		if e.Type == EventMessage {
			key += " " + e.Message
		}
		if seen[key] == nil {
			seen[key] = map[string]bool{}
		}
		v := reflect.ValueOf(e)
		for i := 0; i < v.NumField(); i++ {
			if !v.Field(i).IsZero() {
				seen[key][v.Type().Field(i).Name] = true
			}
		}
	}
	got := map[string]string{}
	for key, fields := range seen {
		var names []string
		for name := range fields {
			names = append(names, name)
		}
		sort.Strings(names)
		got[key] = strings.Join(names, " ")
	}

	want := map[string]string{
		"became_follower":         "Member Term Type",
		"became_leader":           "Member Term Type Votes",
		"election_started":        "Failures Member Term Type",
		"election_timer":          "DurationMs Member Type",
		"election_timer_stopped":  "Member Type",
		"halted":                  "Failures Member Type",
		"lost_quorum":             "Contacted Member Type",
		"message heartbeat":       "Member Message Peer Term Type",
		"message heartbeat_reply": "Granted Member Message Peer Term Type",
		"message request_vote":    "Member Message Peer Term Type",
		"message vote_reply":      "Granted Member Message Peer Term Type",
		"quorum_ended":            "Members Type",
		"quorum_started":          "Members Type",
		"status":                  "Alive Failures Halted LeaderID Member Role Term Type",
		"stopped":                 "Member Type",
		"vote_granted":            "Member Peer Term Type",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("non-zero fields per event type:\n got %#v\nwant %#v", got, want)
	}
}

// logLines installs a logrus hook for the test. The function it returns gives the lines
// logged about one member, each as "level: message", and fails on added fields.
func logLines(t *testing.T) func(id int) []string {
	t.Helper()
	hook := &logrustest.Hook{}
	hooks := logrus.LevelHooks{}
	hooks.Add(hook)
	old := logrus.StandardLogger().ReplaceHooks(hooks)
	level := logrus.GetLevel()
	logrus.SetLevel(logrus.InfoLevel)
	t.Cleanup(func() {
		logrus.StandardLogger().ReplaceHooks(old)
		logrus.SetLevel(level)
	})
	return func(id int) []string {
		var lines []string
		for _, e := range hook.AllEntries() {
			if !strings.HasPrefix(e.Message, fmt.Sprintf("Member %d: ", id)) {
				continue
			}
			if len(e.Data) != 0 {
				t.Errorf("%q has logrus fields %v, want none", e.Message, e.Data)
			}
			lines = append(lines, e.Level.String()+": "+e.Message)
		}
		return lines
	}
}

func checkLines(t *testing.T, id int, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("member %d logged:\n%s\nwant:\n%s", id, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRaftRunLogLines(t *testing.T) {
	t.Run("1 member", func(t *testing.T) {
		lines := logLines(t)
		q, obs := startRun(t, 1)
		haltMember(t, q, obs, 0)
		checkLines(t, 0, lines(0), []string{
			"info: Member 0: Started Raft Node",
			"info: Member 0: Starting election for term 1 (Failures: 1)",
			"info: Member 0: Starting election for term 2 (Failures: 2)",
			"info: Member 0: Starting election for term 3 (Failures: 3)",
			"info: Member 0: Starting election for term 4 (Failures: 4)",
			"info: Member 0: Starting election for term 5 (Failures: 5)",
			"error: Member 0: Exceeded max election failures (5). Stopping.",
			"info: Member 0: Stopped.",
		})
	})

	t.Run("3 members", func(t *testing.T) {
		lines := logLines(t)
		runThreeMembers(t)
		checkLines(t, 1, lines(1), []string{
			"info: Member 1: Started Raft Node",
			"info: Member 1: Starting election for term 1 (Failures: 1)",
			"info: Member 1: Won election for term 1 with 2 votes",
			"warning: Member 1: Lost quorum (contacted 1 peers). Stepping down.",
			"info: Member 1: Becoming Follower for term 1",
			"info: Member 1: Starting election for term 2 (Failures: 1)",
			"info: Member 1: Starting election for term 3 (Failures: 2)",
			"info: Member 1: Starting election for term 4 (Failures: 3)",
			"info: Member 1: Starting election for term 5 (Failures: 4)",
			"info: Member 1: Starting election for term 6 (Failures: 5)",
			"error: Member 1: Exceeded max election failures (5). Stopping.",
			"info: Member 1: Stopped.",
		})
		for _, id := range []int{0, 2} {
			checkLines(t, id, lines(id), []string{
				fmt.Sprintf("info: Member %d: Started Raft Node", id),
				fmt.Sprintf("info: Member %d: Becoming Follower for term 1", id),
				fmt.Sprintf("info: Member %d: Voted for 1 in term 1", id),
				fmt.Sprintf("info: Member %d: Stopped.", id),
			})
		}
	})
}

// stubNode is a protocol other than Raft: member 0 sends a ping when its only timer
// fires, and a member that gets a ping reports it.
type stubNode struct {
	id    int
	pings int
}

func (n *stubNode) Start() []protocol.Output {
	return []protocol.Output{protocol.SetTimer{Name: "tick"}}
}

func (n *stubNode) OnTimer(protocol.TimerName) []protocol.Output {
	return []protocol.Output{protocol.Send{Msg: protocol.Message{From: n.id, To: 1 - n.id, Type: "Ping"}}}
}

func (n *stubNode) OnMessage(protocol.Message) []protocol.Output {
	n.pings++
	return []protocol.Output{protocol.Notify{Event: "pinged", Term: n.pings, Log: "pinged"}, protocol.Halt{}}
}

func (n *stubNode) Status() protocol.Status {
	return protocol.Status{ID: n.id, Role: "Stub", Term: n.pings}
}

func stubProtocol(timers ...protocol.TimerSpec) *protocol.Protocol {
	return &protocol.Protocol{
		Name:            "stub",
		Timers:          timers,
		NewNode:         func(id int, _ []int) protocol.Node { return &stubNode{id: id} },
		DescribeMessage: func(protocol.Message) protocol.MessageInfo { return protocol.MessageInfo{Kind: "ping", Term: 7} },
	}
}

func TestOptionsProtocolRunsItsNodes(t *testing.T) {
	obs := &recordingObserver{}
	proto := stubProtocol(protocol.TimerSpec{Name: "tick", MinMs: 100, MaxMs: 100})
	q := NewQuorumWithOptions(2, NewMockTimer(time.Now()), Options{Observer: obs, Protocol: proto})
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, 2, "initial status", isEventType(EventStatus))

	fireTimer(q, 0, "tick")
	obs.waitCount(t, 0, 1, "stopped", isEventType(EventStopped))
	// The status that follows the stop reports the member dead.
	obs.waitCount(t, 0, 3, "status", isEventType(EventStatus))

	var got []Event
	for _, e := range obs.since(0) {
		if e.Type != EventQuorumStarted && e.Member == 1 || e.Type == EventMessage {
			got = append(got, e)
		}
	}
	want := []Event{
		{Type: EventStatus, Member: 1, Role: "Stub", Alive: true},
		{Type: EventMessage, Member: 0, Peer: 1, Message: "ping", Term: 7},
		{Type: "pinged", Member: 1, Term: 1},
		{Type: EventStopped, Member: 1},
		{Type: EventStatus, Member: 1, Role: "Stub", Term: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("events:\n got %+v\nwant %+v", got, want)
	}
	if s := q.Snapshot(); s[1] != want[4] {
		t.Errorf("Snapshot()[1] = %+v, want %+v", s[1], want[4])
	}
}

func TestOptionsProtocolTooManyTimersPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("no panic for a protocol with more timers than slots")
		}
	}()
	NewQuorumWithOptions(1, NewMockTimer(time.Now()), Options{Protocol: stubProtocol(make([]protocol.TimerSpec, maxTimers+1)...)})
}
