package core

import (
	"encoding/json"
	"maps"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core/bully"
	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

func mustCheckpoint(t *testing.T, q *Quorum) Checkpoint {
	t.Helper()
	cp, err := q.Checkpoint()
	if err != nil {
		t.Fatalf("Checkpoint() error: %v", err)
	}
	return cp
}

// durables decodes the Raft states of cp.
func durables(t *testing.T, cp Checkpoint) map[int]durableRaft {
	t.Helper()
	out := map[int]durableRaft{}
	for id, state := range cp.States {
		out[id] = readDurable(t, state)
	}
	return out
}

// votedCheckpoint is a cluster of four in which member 1 voted for 0 in term 5, member 2
// for itself in term 7, and member 3 for nobody in term 6. Member 0 persisted nothing.
func votedCheckpoint() Checkpoint {
	return Checkpoint{Version: 1, Protocol: "raft", Members: 4, States: map[int][]byte{
		1: []byte(`{"term":5,"votedFor":0}`),
		2: []byte(`{"term":7,"votedFor":2}`),
		3: []byte(`{"term":6,"votedFor":-1}`),
	}}
}

// startRestored starts the cluster of cp on a mock clock that never moves.
func startRestored(t *testing.T, cp Checkpoint) (*Quorum, *recordingObserver) {
	t.Helper()
	obs := &recordingObserver{}
	q, err := NewQuorumFromCheckpoint(cp, NewMockTimer(time.Now()), Options{Observer: obs})
	if err != nil {
		t.Fatalf("NewQuorumFromCheckpoint() error: %v", err)
	}
	q.Start()
	t.Cleanup(q.Stop)
	obs.waitCount(t, 0, cp.Members, "initial election_timer", isEventType(EventElectionTimer))
	return q, obs
}

func TestCheckpointCapturesRaftState(t *testing.T) {
	q, obs := startRun(t, 3)
	if cp := mustCheckpoint(t, q); len(cp.States) != 0 {
		t.Errorf("states before the first Persist: %v, want none", cp.States)
	}
	// Each other member is down before it could hear of another term; what it persisted stays.
	q.KillMember(0)
	askVote(t, q, obs, 4, 0, 1)
	q.KillMember(1)
	fireTimer(q, 2, raft.TimerElection) // Member 2 votes for itself in term 1

	cp := mustCheckpoint(t, q)
	if cp.Version != CheckpointVersion || cp.Protocol != "raft" || cp.Members != 3 {
		t.Errorf("checkpoint header: %+v, want version %d, raft and 3 members", cp, CheckpointVersion)
	}
	if got, want := durables(t, cp), (map[int]durableRaft{1: {4, 0}, 2: {1, 2}}); !maps.Equal(got, want) {
		t.Errorf("checkpoint states: %+v, want %+v", got, want)
	}
}

func TestCheckpointNamesDefaultProtocol(t *testing.T) {
	q := NewQuorum(3, NewMockTimer(time.Now()), nil)
	t.Cleanup(q.Stop)
	if cp := mustCheckpoint(t, q); cp.Protocol != "raft" {
		t.Errorf("Protocol = %q, want raft", cp.Protocol)
	}
}

func TestCheckpointCopies(t *testing.T) {
	src := votedCheckpoint()
	q, err := NewQuorumFromCheckpoint(src, NewMockTimer(time.Now()), Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(q.Stop)
	src.States[1][0] = 'X'
	delete(src.States, 2)
	got := mustCheckpoint(t, q)
	got.States[3][0] = 'X'
	delete(got.States, 1)
	if cp, want := mustCheckpoint(t, q), votedCheckpoint(); !reflect.DeepEqual(cp, want) {
		t.Errorf("checkpoint after its caller changed the one it passed and the one it got: %v, want %v", cp.States, want.States)
	}
}

// Neither a member that is handling an event nor a caller that holds the quorum's lock, as
// Stop does while it waits, keeps Checkpoint waiting.
func TestCheckpointTakesNoOuterLock(t *testing.T) {
	q, _ := startRun(t, 3)
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, m := range q.members {
		m.mu.Lock()
		defer m.mu.Unlock()
	}
	got := make(chan error, 1)
	go func() {
		_, err := q.Checkpoint()
		got <- err
	}()
	if err := waitForChannelReceive(t, got, 5*time.Second, "Checkpoint while every lock is held"); err != nil {
		t.Errorf("Checkpoint() error: %v", err)
	}
}

func TestCheckpointJSON(t *testing.T) {
	data, err := json.Marshal(Checkpoint{Version: 1, Protocol: "raft", Members: 2, States: map[int][]byte{1: []byte("hi")}})
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"version":1,"protocol":"raft","members":2,"states":{"1":"aGk="}}`; string(data) != want {
		t.Errorf("JSON = %s, want %s", data, want)
	}
	if data, err = json.Marshal(votedCheckpoint()); err != nil {
		t.Fatal(err)
	}
	var back Checkpoint
	if err := json.Unmarshal(data, &back); err != nil || !reflect.DeepEqual(back, votedCheckpoint()) {
		t.Errorf("round trip = %+v, %v", back, err)
	}
}

func TestCheckpointRefusedByProtocol(t *testing.T) {
	q := NewQuorumWithOptions(3, NewMockTimer(time.Now()), Options{Protocol: bully.Protocol()})
	t.Cleanup(q.Stop)
	if cp, err := q.Checkpoint(); err == nil {
		t.Errorf("Checkpoint() under Bully = %+v, want an error", cp)
	}
	cp := Checkpoint{Version: 1, Protocol: "bully", Members: 3}
	if _, err := NewQuorumFromCheckpoint(cp, NewMockTimer(time.Now()), Options{Protocol: bully.Protocol()}); err == nil {
		t.Error("NewQuorumFromCheckpoint() under Bully returned no error")
	}
}

func TestValidateCheckpoint(t *testing.T) {
	const minMembers, maxMembers = 2, 5
	with := func(change func(*Checkpoint)) Checkpoint {
		cp := votedCheckpoint()
		change(&cp)
		return cp
	}
	state := func(id int, s string) Checkpoint {
		return with(func(cp *Checkpoint) { cp.States[id] = []byte(s) })
	}
	cases := []struct {
		name  string
		proto *protocol.Protocol
		cp    Checkpoint
		want  string // Part of the error; empty when the checkpoint is valid
	}{
		{"valid", raft.Protocol(), votedCheckpoint(), ""},
		{"no states", raft.Protocol(), with(func(cp *Checkpoint) { cp.States = nil }), ""},
		{"empty state", raft.Protocol(), state(1, ""), ""},
		{"fewest members", raft.Protocol(), Checkpoint{Version: 1, Protocol: "raft", Members: minMembers}, ""},
		{"most members", raft.Protocol(), Checkpoint{Version: 1, Protocol: "raft", Members: maxMembers}, ""},

		{"no protocol", nil, votedCheckpoint(), "no protocol"},
		{"no durable state", bully.Protocol(), with(func(cp *Checkpoint) { cp.Protocol = "bully" }), "no durable state"},
		{"version 0", raft.Protocol(), with(func(cp *Checkpoint) { cp.Version = 0 }), "version 0"},
		{"version 2", raft.Protocol(), with(func(cp *Checkpoint) { cp.Version = 2 }), "version 2"},
		{"other protocol", raft.Protocol(), with(func(cp *Checkpoint) { cp.Protocol = "bully" }), `"bully"`},
		{"too few members", raft.Protocol(), Checkpoint{Version: 1, Protocol: "raft", Members: minMembers - 1}, "1 members"},
		{"too many members", raft.Protocol(), Checkpoint{Version: 1, Protocol: "raft", Members: maxMembers + 1}, "6 members"},
		{"negative ID", raft.Protocol(), state(-1, ""), "member -1"},
		{"ID past the last", raft.Protocol(), state(4, ""), "member 4"},
		{"state that is not JSON", raft.Protocol(), state(3, "{"), "member 3"},
		{"state without a vote", raft.Protocol(), state(2, `{"term":1}`), "member 2"},
		{"negative term", raft.Protocol(), state(0, `{"term":-1,"votedFor":-1}`), "member 0"},
		{"vote for a stranger", raft.Protocol(), state(1, `{"term":1,"votedFor":4}`), "member 1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := ValidateCheckpoint(c.proto, c.cp, minMembers, maxMembers)
			if c.want == "" && err != nil {
				t.Errorf("error %v, want none", err)
			}
			if c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)) {
				t.Errorf("error %v, want one with %q", err, c.want)
			}
		})
	}
}

// A malformed checkpoint is an error, never a panic or a huge allocation.
func TestNewQuorumFromMalformedCheckpoint(t *testing.T) {
	for _, members := range []int{math.MinInt, -1, 0, maxCheckpointMembers + 1, math.MaxInt} {
		cp := Checkpoint{Version: 1, Protocol: "raft", Members: members}
		if q, err := NewQuorumFromCheckpoint(cp, NewMockTimer(time.Now()), Options{}); err == nil || q != nil {
			t.Errorf("%d members: got %v, %v, want an error", members, q, err)
		}
	}
	cp := votedCheckpoint()
	cp.States[1] = []byte("nope")
	if q, err := NewQuorumFromCheckpoint(cp, NewMockTimer(time.Now()), Options{}); err == nil || q != nil {
		t.Errorf("corrupt state: got %v, %v, want an error", q, err)
	}
}

func TestRestoredQuorumKeepsTermsAndVotes(t *testing.T) {
	q, obs := startRestored(t, votedCheckpoint())
	for id, term := range []int{0, 5, 7, 6} {
		want := Event{Type: EventStatus, Member: id, Role: raft.Follower.String(), Term: term, LeaderID: -1, Alive: true}
		if got := q.Snapshot()[id]; got != want {
			t.Errorf("status of member %d: %+v, want %+v", id, got, want)
		}
		if got := obs.matching(0, ofMember(id, EventStatus)); len(got) != 1 || got[0] != want {
			t.Errorf("status events of member %d: %+v, want %+v", id, got, want)
		}
	}
	if e := askVote(t, q, obs, 5, 2, 1); e.Granted || e.Term != 5 {
		t.Errorf("reply of member 1 to a competing candidate: %+v, want a refusal in term 5", e)
	}
	if e := askVote(t, q, obs, 5, 0, 1); !e.Granted || e.Term != 5 {
		t.Errorf("reply of member 1 to the candidate it voted for: %+v, want the same vote in term 5", e)
	}
	if e := askVote(t, q, obs, 7, 1, 2); e.Granted || e.Term != 7 {
		t.Errorf("reply of member 2, which voted for itself: %+v, want a refusal in term 7", e)
	}
	if e := askVote(t, q, obs, 6, 1, 3); !e.Granted || e.Term != 6 {
		t.Errorf("reply of member 3, which had not voted: %+v, want a vote in term 6", e)
	}
}

// The restored states count as persisted at once, before any member persists again.
func TestRestoredStateIsDurableAtOnce(t *testing.T) {
	q, obs := startRestored(t, votedCheckpoint())
	if got, want := mustCheckpoint(t, q), votedCheckpoint(); !reflect.DeepEqual(got, want) {
		t.Errorf("Checkpoint() right after the restore: %v, want %v", got.States, want.States)
	}
	q.KillMember(1)
	reviveRaft(t, q, obs, 1, 5)
	if got, want := durables(t, mustCheckpoint(t, q)), durables(t, votedCheckpoint()); !maps.Equal(got, want) {
		t.Errorf("states after the revive: %+v, want %+v", got, want)
	}
	if e := askVote(t, q, obs, 5, 2, 1); e.Granted {
		t.Errorf("the revived member voted again in term 5: %+v", e)
	}
}
