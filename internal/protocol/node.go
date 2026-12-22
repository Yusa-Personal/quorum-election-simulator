package protocol

// TimerName names one of a protocol's timers.
type TimerName string

// Node is one member's protocol state machine.
type Node interface {
	// Start returns the outputs for a member that has just started.
	Start() []Output
	// OnMessage handles one message delivered to the member.
	OnMessage(Message) []Output
	// OnTimer handles the named timer firing. An unknown name returns nil.
	OnTimer(TimerName) []Output
	// Status returns a copy of the member's state.
	Status() Status
}

// Status is a read-only copy of a Node's state. It is comparable, so a runtime can
// detect a change with !=.
type Status struct {
	ID       int
	Role     string
	Term     int
	LeaderID int
	Failures int
	Halted   bool
}

// Output is a decision made by a Node. The runtime executes outputs in order.
type Output interface{ isOutput() }

// Send delivers Msg to Msg.To.
type Send struct{ Msg Message }

// SetTimer arms the named timer, replacing it if it is already armed.
type SetTimer struct{ Name TimerName }

// CancelTimer disarms the named timer.
type CancelTimer struct{ Name TimerName }

// Halt stops the member; it handles no further events.
type Halt struct{}

// Notify reports something observable. Event names what happened; the other fields
// that do not apply to Event are zero. Log and Level are the text and level to log.
type Notify struct {
	Event     string
	Peer      int
	Term      int
	Votes     int
	Failures  int
	Contacted int
	Log       string
	Level     Level
}

func (Send) isOutput()        {}
func (SetTimer) isOutput()    {}
func (CancelTimer) isOutput() {}
func (Halt) isOutput()        {}
func (Notify) isOutput()      {}

// Level is the severity of a Notify log line.
type Level int

const (
	Info Level = iota
	Warn
	Error
)

// TimerSpec describes one of a protocol's timers. A fixed duration has MaxMs == MinMs;
// otherwise the runtime draws one from [MinMs, MaxMs). A Periodic timer fires
// repeatedly until cancelled. A Countdown timer fires once, and the runtime reports
// when it is armed and cancelled.
type TimerSpec struct {
	Name      TimerName
	MinMs     int64
	MaxMs     int64
	Periodic  bool
	Countdown bool
}

// MessageInfo is what an observer shows of a message.
type MessageInfo struct {
	Kind    string
	Term    int
	Granted bool
}

// Protocol describes one consensus protocol to the runtime.
type Protocol struct {
	Name            string
	Timers          []TimerSpec
	NewNode         func(id int, members []int) Node
	DescribeMessage func(Message) MessageInfo
}
