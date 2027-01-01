package engine

import (
	"bytes"
	"fmt"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// RecordKind names what a Record reports.
type RecordKind string

const (
	Persisted   RecordKind = "persisted"
	Revived     RecordKind = "revived"
	MessageSent RecordKind = "message_sent"
	// TimerSet is a SetTimer output. A periodic timer that arms itself again writes none.
	TimerSet RecordKind = "timer_set"
	// TimerCancelled is a CancelTimer output for an armed timer, or for the Countdown
	// timer whether it was armed or not.
	TimerCancelled RecordKind = "timer_cancelled"
	Notified       RecordKind = "notify"
	// StatusChanged follows the records of the event that changed the status.
	StatusChanged RecordKind = "status"
	Stopped       RecordKind = "stopped"
)

// Record is one thing that happened to a member. Fields that do not apply to Kind are zero.
type Record struct {
	AtMs   int64 // Virtual time
	Member int   // The sender for MessageSent
	Kind   RecordKind

	State   []byte               // Persisted
	Message protocol.Message     // MessageSent
	Info    protocol.MessageInfo // MessageSent: the protocol's description of Message
	Timer   protocol.TimerName   // TimerSet, TimerCancelled
	// DurationMs is the timer's duration for TimerSet and the latency for MessageSent.
	DurationMs int64
	Notify     protocol.Notify // Notified
	Status     protocol.Status // StatusChanged
}

// Trace is the records of a run in the order they happened.
type Trace []Record

// Encode returns the trace as text, one line per record. A message's payload appears only
// as its description, since a payload has no encoding of its own.
func (t Trace) Encode() []byte {
	var b bytes.Buffer
	for _, r := range t {
		fmt.Fprintf(&b, "%d %d %s", r.AtMs, r.Member, r.Kind)
		switch r.Kind {
		case Persisted:
			fmt.Fprintf(&b, " state=%q", string(r.State))
		case MessageSent:
			fmt.Fprintf(&b, " from=%d to=%d type=%q kind=%q term=%d granted=%t latency=%d",
				r.Message.From, r.Message.To, r.Message.Type, r.Info.Kind, r.Info.Term, r.Info.Granted, r.DurationMs)
		case TimerSet:
			fmt.Fprintf(&b, " timer=%q duration=%d", r.Timer, r.DurationMs)
		case TimerCancelled:
			fmt.Fprintf(&b, " timer=%q", r.Timer)
		case Notified:
			n := r.Notify
			fmt.Fprintf(&b, " event=%q peer=%d term=%d votes=%d failures=%d contacted=%d level=%d log=%q",
				n.Event, n.Peer, n.Term, n.Votes, n.Failures, n.Contacted, n.Level, n.Log)
		case StatusChanged:
			s := r.Status
			fmt.Fprintf(&b, " id=%d role=%q term=%d leader=%d failures=%d halted=%t",
				s.ID, s.Role, s.Term, s.LeaderID, s.Failures, s.Halted)
		}
		b.WriteByte('\n')
	}
	return b.Bytes()
}
