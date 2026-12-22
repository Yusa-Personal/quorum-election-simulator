// Package protocol holds the message envelope that the transport in internal/core carries,
// so that a protocol package can use the transport without the transport importing it.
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
