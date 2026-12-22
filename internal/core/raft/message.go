package raft

import "github.com/Anthya1104/quorum-election-cli/internal/protocol"

// Message is the transport's envelope; Raft's payloads are the structs below.
type Message = protocol.Message

// MessageType is the transport's message kind; Raft's values are the Msg constants.
type MessageType = protocol.MessageType

// Message types
const (
	MsgRequestVote        MessageType = "RequestVote"
	MsgRequestVoteReply   MessageType = "RequestVoteReply"
	MsgAppendEntries      MessageType = "AppendEntries"
	MsgAppendEntriesReply MessageType = "AppendEntriesReply"
)

type RequestVoteArgs struct {
	Term         int
	CandidateID  int
	LastLogIndex int
	LastLogTerm  int
}

type RequestVoteReply struct {
	Term        int
	VoteGranted bool
}

type AppendEntriesArgs struct {
	Term         int
	LeaderID     int
	PrevLogIndex int
	PrevLogTerm  int
	Entries      []interface{} // Log entries, empty for heartbeat
	LeaderCommit int
}

type AppendEntriesReply struct {
	Term    int
	Success bool
}
