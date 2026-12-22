---
id: protocol-select
status: ready
created: 2026-12-22T11:45:00+08:00
dependsOn: [protocol-scenarios]
merge: runner
---
## Goal

Plan step P0-6 of the multi-protocol work, tracked as issue #97 under
issue #90. This file is the whole scope; the issues are background.

There is no protocol setting anywhere: `sim.Config` has only `Members` and `TimeScale` (internal/sim/session.go:38-43), and the CLI has only members, addr and slowmo (internal/cobra/cobra.go:49-52). The WASM start options and `SourceOptions` likewise carry only members and time scale (cmd/wasm/main.go:39-45, web/src/sim/source.ts:17-20). Viewers also need to know which protocol a cluster runs.

Scope:

- New `internal/protocol/registry` with `Lookup(name string) (*protocol.Protocol, bool)`, `Names() []string` and `Default = "raft"`.
- `internal/core/observer.go`: `Event.Protocol string 'json:"protocol,omitempty"'`, set by `Quorum.Start` (internal/core/quorum.go:180).
- `internal/sim/session.go`: `Config.Protocol string` (empty means `registry.Default`), resolved through the registry and passed to `NewQuorumWithOptions`. A name the registry does not know runs the default: the callers validate it (cobra) or warn (wasm) first; `Snapshot`'s `quorum_started` (internal/sim/session.go:346) carries it.
- `internal/cobra/cobra.go`: a persistent `--protocol` flag; unknown names make the command return an error listing the valid ones. `playCmd` becomes `RunE` for that.
- `internal/service/quorum_service.go`: `RunQuorumSetup` gains a `protocol string` parameter.
- `internal/web/server.go`: `/api/config` adds `protocol` and `protocols`.
- `cmd/wasm/main.go`: reads `opts.protocol`; an unknown name falls back to Raft with one console warning. The doc comment at the top of the file lists the new option.
- `web/src/sim/events.ts`: `protocol?: string`.
- `web/src/sim/source.ts`: `protocol?: string` on `SourceOptions`, which `QuorumSimApi.start` takes, so the TypeScript side matches `cmd/wasm`. Nothing sets it yet.

Line numbers refer to `main` at `d1d4f79`. Earlier items of this chain move them;
the named files and symbols are the reference.

## Acceptance criteria

1. With no flag or option, `play`, `serve` and the static site run Raft exactly as before, apart from the new `protocol` and `protocols` JSON fields. All existing Go and Node tests pass unmodified.
2. `play --protocol nosuch` and `serve --protocol nosuch` exit non-zero before starting a cluster and list the valid names.
3. Live `quorum_started` events and snapshot `quorum_started` events carry `"protocol":"raft"` (session and server tests).
4. `internal/core/event_contract_test.go` passes with `protocol?` added to `web/src/sim/events.ts`.
5. `GET /api/config` includes `protocol` and `protocols`. The existing config tests keep passing (they decode partial structs, internal/web/server_test.go:108-115).
6. WASM `start({protocol:"nosuch"})` runs Raft and logs one warning. Stated under Unresolved if it cannot be run headless.
7. A new registry test covers `Lookup` for known and unknown names and checks that `Names()` includes `raft`.
8. The full check of `docs/night-runner.md` section 4.1 passes.

## Out of scope

- A page selector or `?protocol=` handling in `web/src/main.ts` (issue #105).
- Switching protocol in a running session.
