---
id: protocol-envelope
status: ready
created: 2026-12-22T11:40:00+08:00
dependsOn: []
merge: runner
---
## Goal

Plan step P0-1 of the multi-protocol work, tracked as issue #92 under
issue #90. This file is the whole scope; the issues are background.

The transport is typed on the Raft package: `Networker`, `DirectNetworker`, `observedNetworker` and `Member.Inbox` all use `raft.Message` (internal/core/quorum.go:38-72, 76-103; internal/core/member.go:27). The envelope itself is already generic in shape (internal/core/raft/message.go:3-8). Moving it out lets a second protocol use the transport without importing Raft.

Scope:

- New `internal/protocol/message.go`: `type MessageType string`; `type Message struct{ From, To int; Type MessageType; Payload any }`.
- `internal/core/raft/message.go`: `type Message = protocol.Message`, `type MessageType = protocol.MessageType`. The four `Msg*` constants become the string values `"RequestVote"`, `"RequestVoteReply"`, `"AppendEntries"` and `"AppendEntriesReply"`. The payload structs stay where they are.
- `internal/core/quorum.go`, `internal/core/member.go`, and `messageEvent` in `internal/core/observer.go`: use `protocol.Message`.
- `docs/architecture.md`: this item changes a documented rule. The two statements that
  `raft` imports nothing (the package list under the diagram, and the row of the rules
  table) say instead that `raft` imports only `internal/protocol`, and the package
  diagram gains `internal/protocol` with the edges from `core` and `raft`. Nothing else
  in the documentation changes.

Line numbers refer to `main` at `d1d4f79`. Earlier items of this chain move them;
the named files and symbols are the reference.

## Acceptance criteria

1. `internal/protocol` imports no repository package.
2. `internal/core/raft` imports only `internal/protocol`.
3. No non-test file in `internal/core` outside `raft/` names `raft.Message`. (`internal/core/observer.go` may still switch on Raft payload types.)
4. No test file changes, and `go test -race ./...` passes. The proof is the whole existing suite: `internal/core/raft/node_test.go` uses `Message{…Type: MsgRequestVoteReply…}` through the alias, and `internal/core/observer_test.go:99-109, 183-184` use `raft.Message` and `chan raft.Message`.
5. `internal/core/event_contract_test.go` passes, and every message event's JSON is unchanged: `TestLatencyDelaysDelivery` and `TestObserverSeesElection` pass unmodified.
6. The only visible difference is the "Dropped message" warning (internal/core/quorum.go:67), which now prints the type name instead of an integer. The pull request says so.
7. `docs/architecture.md` states that `raft` imports only `internal/protocol`, in both places
   that said it imports nothing, and its package diagram shows `internal/protocol`.
8. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- Generics.
- Moving the payload structs.
- Changing outputs, timers, events or the front end.
- Any other documentation, including the rest of `docs/architecture.md`.
