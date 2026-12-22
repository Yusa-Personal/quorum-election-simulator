// Package protocol holds the message envelope that the transport in internal/core carries,
// so that a protocol package can use the transport without the transport importing it.
// It also defines Node, the neutral interface between a protocol and the runtime that
// drives it, and Protocol, which describes one protocol to the runtime.
//
// A Node has no goroutines, timers or I/O. The runtime calls Start once, then OnMessage
// for each delivered message and OnTimer for each timer that fires, and executes the
// returned outputs in order.
//
// # Timers
//
// Timers are named by the protocol's TimerSpec values:
//
//   - SetTimer arms the named timer. Re-setting a name replaces the timer.
//   - CancelTimer disarms the named timer. Cancelling an unarmed timer leaves it
//     unarmed; the runtime still reports a cancel of the Countdown timer.
//   - The runtime never delivers a cancelled or replaced timer.
//   - Durations are milliseconds, and the runtime picks the random value: when MaxMs is
//     greater than MinMs, it draws a duration from [MinMs, MaxMs) each time it arms the
//     timer. The protocol never draws it.
package protocol

// MessageType names the kind of a message, such as "RequestVote". Each protocol defines
// its own values.
type MessageType string

// Message is one message between members. Payload is defined by the protocol of Type.
type Message struct {
	From    int
	To      int
	Type    MessageType
	Payload any
}
