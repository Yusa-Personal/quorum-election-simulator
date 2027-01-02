package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Anthya1104/quorum-election-cli/internal/core"
	"github.com/Anthya1104/quorum-election-cli/internal/sim"
)

// newPausedServer serves a session of three members whose clock stands still.
func newPausedServer(t *testing.T, proto string) (*httptest.Server, *sim.Session) {
	t.Helper()
	hub := NewHub()
	session := sim.New(sim.Config{Members: 3, TimeScale: 1, Protocol: proto}, hub.Publish)
	session.Pause()
	session.Start()
	srv := httptest.NewServer(NewServer(session, hub))
	t.Cleanup(func() {
		srv.Close()
		session.Close()
	})
	for deadline := time.Now().Add(5 * time.Second); len(session.Snapshot()) != 5; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the first cluster did not start")
		}
	}
	return srv, session
}

// answer reads a response and returns its status, its content type and its text.
func answer(t *testing.T, resp *http.Response, err error) (int, string, string) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(body)
}

func getCheckpoint(t *testing.T, srv *httptest.Server) (int, string, string) {
	t.Helper()
	resp, err := http.Get(srv.URL + "/api/checkpoint")
	return answer(t, resp, err)
}

func postRestore(t *testing.T, srv *httptest.Server, body string) (int, string) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/api/restore", "application/json", strings.NewReader(body))
	status, _, text := answer(t, resp, err)
	return status, text
}

// wrapped is the body that sends checkpoint to /api/restore.
func wrapped(t *testing.T, checkpoint string) string {
	t.Helper()
	body, err := json.Marshal(map[string]string{"checkpoint": checkpoint})
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}

// saved is a cluster of two: member 0 voted for 1 in term 7, member 1 starts fresh.
const saved = `{"version":1,"protocol":"raft","members":2,"states":{"0":"eyJ0ZXJtIjo3LCJ2b3RlZEZvciI6MX0="}}`

func TestCheckpointAndRestore(t *testing.T) {
	srv, session := newPausedServer(t, "raft")
	if status, text := postRestore(t, srv, wrapped(t, saved)); status != http.StatusNoContent || text != "" {
		t.Fatalf("POST /api/restore = %d %q, want 204", status, text)
	}
	status, contentType, text := getCheckpoint(t, srv)
	if status != http.StatusOK || contentType != "application/json" || strings.TrimSpace(text) != saved {
		t.Fatalf("GET /api/checkpoint = %d %s %s, want 200 application/json %s", status, contentType, text, saved)
	}

	// What the server sent comes back as it is, after the cluster was replaced.
	session.Restart(5)
	for deadline := time.Now().Add(5 * time.Second); session.Snapshot()[0].Members != 5; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the cluster did not restart")
		}
	}
	if status, text := postRestore(t, srv, wrapped(t, text)); status != http.StatusNoContent {
		t.Fatalf("POST /api/restore = %d %q, want 204", status, text)
	}
	snap := session.Snapshot()
	if len(snap) != 4 || snap[0].Members != 2 || snap[1].Term != 7 || snap[2].Term != 0 {
		t.Errorf("Snapshot() after the restore = %+v, want 2 members at terms 7 and 0", snap)
	}
}

func TestCheckpointUnavailable(t *testing.T) {
	srv, _ := newPausedServer(t, "bully")
	if status, _, text := getCheckpoint(t, srv); status != http.StatusConflict || strings.TrimSpace(text) == "" {
		t.Errorf("GET /api/checkpoint under Bully = %d %q, want 409 and a reason", status, text)
	}
	if status, text := postRestore(t, srv, wrapped(t, saved)); status != http.StatusBadRequest || strings.TrimSpace(text) == "" {
		t.Errorf("POST /api/restore under Bully = %d %q, want 400 and a reason", status, text)
	}

	hub := NewHub()
	notStarted := sim.New(sim.Config{Members: 3, TimeScale: 1}, hub.Publish)
	t.Cleanup(notStarted.Close)
	idle := httptest.NewServer(NewServer(notStarted, hub))
	t.Cleanup(idle.Close)
	if status, _, _ := getCheckpoint(t, idle); status != http.StatusConflict {
		t.Errorf("GET /api/checkpoint before a cluster = %d, want 409", status)
	}
}

func TestRestoreRefusesBadBody(t *testing.T) {
	srv, session := newPausedServer(t, "raft")
	if status, text := postRestore(t, srv, wrapped(t, saved)); status != http.StatusNoContent {
		t.Fatalf("POST /api/restore = %d %q, want 204", status, text)
	}
	before := session.Snapshot()

	with := func(old, new string) string {
		t.Helper()
		if !strings.Contains(saved, old) {
			t.Fatalf("%s is not in the saved checkpoint", old)
		}
		return wrapped(t, strings.Replace(saved, old, new, 1))
	}
	for _, c := range []struct{ name, body string }{
		{"no body", ``},
		{"body that is not JSON", `nope`},
		{"missing field", `{}`},
		{"empty field", `{"checkpoint": ""}`},
		{"object in place of a string", `{"checkpoint": ` + saved + `}`},
		{"inner text that is not JSON", wrapped(t, `nope`)},
		{"inner JSON cut short", wrapped(t, saved[:40])},
		{"inner null", wrapped(t, `null`)},
		{"key that is no ID", with(`"0":`, `"a":`)},
		{"state that is not base64", with(`eyJ0`, `*`)},
		{"wrong version", with(`"version":1`, `"version":2`)},
		{"wrong protocol", with(`"raft"`, `"bully"`)},
		{"no members", with(`"members":2`, `"members":0`)},
		{"too many members", with(`"members":2`, `"members":10`)},
		{"ID past the last", with(`"0":`, `"2":`)},
		{"negative ID", with(`"0":`, `"-1":`)},
		{"corrupt state", with(`eyJ0`, `AAAA`)},
	} {
		if status, text := postRestore(t, srv, c.body); status != http.StatusBadRequest || strings.TrimSpace(text) == "" {
			t.Errorf("%s: %d %q, want 400 and a reason", c.name, status, text)
		}
		if _, _, text := getCheckpoint(t, srv); strings.TrimSpace(text) != saved {
			t.Errorf("%s: the checkpoint is now %s, want it unchanged", c.name, text)
		}
	}
	if after := session.Snapshot(); !reflect.DeepEqual(after, before) || after[1].Type != core.EventStatus || !after[1].Alive {
		t.Errorf("the refused bodies changed the cluster from %+v to %+v", before, after)
	}
}
