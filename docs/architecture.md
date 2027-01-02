# Architecture

How the code is layered, which seams connect the layers, and what checks each
rule. It states rules and points at the code; read the code for types and
fields. Build and run instructions are in the [readme](../readme.md).

## Go packages

Arrows are imports, as `go list` reports them (`cmd/wasm` with
`GOOS=js GOARCH=wasm`).

```mermaid
flowchart TB
    main["cmd (main.go)"] --> cobra["internal/cobra"]
    main --> logger["internal/logger"]
    main --> config["internal/config"]
    logger --> config
    cobra --> config
    cobra --> registry["internal/protocol/registry"]
    cobra --> service["internal/service"]
    cobra --> web["internal/web"]
    cobra --> sim["internal/sim"]
    wasm["cmd/wasm"] --> sim
    wasm --> core["internal/core"]
    wasm --> registry
    web --> sim
    web --> core
    web --> registry
    service --> core
    service --> registry
    sim --> core
    sim --> registry
    sim --> protocol["internal/protocol"]
    registry --> raft["internal/core/raft"]
    registry --> bully["internal/core/bully"]
    registry --> protocol
    core --> raft
    core --> protocol
    raft --> protocol
    bully --> protocol
    engine["internal/engine"] --> protocol
```

- `internal/protocol` holds the message envelope, `Node` (the interface between
  a protocol and the runtime), the outputs a node returns, and `Protocol`,
  which describes one protocol to the runtime: its name, timers, node
  constructor, message descriptions and scenarios, the roles, message kinds and
  events it can produce, and how a stopped member may start again: from the state
  it persisted (`RestoreNode`), with a node that remembers nothing
  (`FreshRevive`), or not at all.
- `internal/protocol/registry` finds a protocol by name. It holds `raft`, the
  default, and `bully`.
- `internal/core/raft` holds the election rules and state of one Raft node, and
  in `protocol.go` the adapter that makes it a `protocol.Node`. Of this
  repository's packages it imports only `internal/protocol`; it has no
  goroutines, time, randomness, logging or transport.
- `internal/core/bully` holds the Bully election rules and state of one node,
  which is a `protocol.Node` itself and needs no adapter. It has the same import
  rule and the same absences as `raft`.
- `internal/core` runs a cluster of any `protocol.Protocol`: one goroutine per
  `Member`, timers, message delivery, the state each member persisted, logging,
  and the event stream. It imports `raft` only for the protocol that runs when
  none is given. It knows nothing about the CLI, the browser or slow motion.
- `internal/engine` runs the nodes of a protocol on one thread in virtual time,
  so the same input always gives the same trace. Only its own tests use it; they
  run Raft and Bully.
- `internal/sim` keeps one cluster running for a viewer. It owns the
  simulation clock (`sim.Clock`: pause, resume and a time factor), simulated
  message latency, kill, revive, restart, and restart after every member stops.
  It knows nothing about HTTP or JavaScript.
- `internal/web` exposes a `sim.Session` over HTTP and Server-Sent Events and
  serves the front end embedded from `internal/web/dist`.
- `cmd/wasm` exposes a `sim.Session` to JavaScript as `globalThis.quorumSim`.
- `internal/service` is the interactive `play` command. It drives
  `core.Quorum` directly and does not use `internal/sim`.
- `internal/cobra` wires the `play`, `serve` and `version` commands;
  `internal/config` and `internal/logger` hold the version and log setup.

## Front end (`web/src`)

Arrows are the imports the folder rule allows; each folder may also import
from itself.

```mermaid
flowchart TB
    entry["main.ts, concepts.ts (entry files)"] --> ui["ui/"]
    entry --> scenery["scenery/"]
    entry --> scene["scene/"]
    entry --> simts["sim/"]
    entry --> i18n["i18n/"]
    entry --> protocols["protocols/"]
    protocols --> simts
    protocols --> i18n
    ui --> simts
    ui --> i18n
    scenery --> scene
    scenery --> simts
    scene --> simts
    scene --> assets["assets/"]
    scene --> i18n
```

- `sim/` turns the event stream into cluster state, mirrors the simulation
  clock (`clock.ts`) and talks to the simulation. It knows nothing about
  three.js or how anything is drawn. It imports no other folder, `i18n/`
  included: a source exposes the key of its name (`labelKey`), and the HUD
  resolves it.
- `i18n/` holds the player-visible text: the Traditional Chinese and English
  dictionaries (`zh-Hant.ts`, `en.ts`) and, in `index.ts`, `t`, `setLang`,
  `onLangChange` and `detectLang`. It imports no other folder.
- `protocols/` holds what the page shows of each protocol, as a `ProtocolView`
  (`types.ts`): the subtitle, stats, legend, feed lines, the packet style of a
  message kind, the pose and label of a role, the split-vote button, how a
  stopped member can be brought back (`reviveMode`), and the legend's tip. A view
  holds dictionary keys, never resolved text. `raft.ts` and `bully.ts` are the
  views; `protocolView` in `index.ts` finds one by the protocol's id, returns
  Raft's when there is no id, and builds the neutral view of `neutral.ts` for an
  id without a view. No other folder imports `protocols/`: the entry files hand
  each part what it needs.
- `scene/` holds three.js building blocks that every theme shares: the stage,
  members, packets, shapes, palette and seeded randomness. It imports `i18n/`
  for member labels and `assets/` for model files.
- `assets/` holds model files and the scripts that build them; it has no
  TypeScript.
- `scenery/` holds the themes, each built from `scene/` parts.
- `ui/` is the HTML overlay. It reads `sim/` state and reports user actions
  through callbacks; it knows nothing about three.js.
- `main.ts` (the visualizer) and `concepts.ts` (a development page that
  compares themes) wire the folders together. `main.ts` chooses the language
  before the HUD is first built and wires the HUD's language toggle. It takes
  the view from the protocol that each `quorum_started` event names; until the
  first one, the static site goes by `?protocol=` and a page from `serve` shows
  Raft's. `concepts.ts` always uses Raft's view.

## Seams

| Seam | Defined in | What it separates |
| --- | --- | --- |
| `protocol.Node`, `protocol.Output` | `internal/protocol/node.go` | A protocol's rules from the runtime that drives them. The node returns ordered decisions; `Member.apply` in `internal/core/member.go` executes them. |
| `protocol.Persist`, `Protocol.RestoreNode` | `internal/protocol/node.go` | What a protocol must remember from where it is kept. The node encodes its state in a `Persist` output; `Member.apply` records it, before the outputs that follow, in a slot that `Quorum` keeps in memory for each member; `Quorum.ReviveMember` passes the last record to `RestoreNode`. |
| `protocol.TimerSpec` | `internal/protocol/node.go` | What a protocol's timers are from how they run. The protocol names each timer with its range in milliseconds; `Member` draws the duration, arms the timer and hands its fire to `OnTimer`. |
| `protocol.Scenario` | `internal/protocol/node.go` | Which timers a forced situation fires from firing them. The protocol picks them from the members' statuses; `Quorum.RunScenario` in `internal/core/quorum.go` locks the members and fires them. |
| Registry | `internal/protocol/registry/registry.go` | The name a user chooses from the package that implements it. `Lookup`, `Names` and `Default` serve `--protocol`, `sim.Config.Protocol` and the `protocol` option of `quorumSim.start`, which the static site fills from `?protocol=`. `--protocol` refuses an unknown name; the other two run the default. |
| `raft.Output` | `internal/core/raft/output.go` | Raft's rules from the neutral interface. `raft.Node` returns these decisions, and `translate` in `internal/core/raft/protocol.go` turns them into `protocol.Output` values with their event names and log lines. Bully has no such layer: `bully.Node` returns `protocol.Output` values itself. |
| `core.Timer` | `internal/core/timer.go` | The members' timers and delayed calls. `RealTimer` and `MockTimer` (`internal/core/test_util_test.go`) implement it; a `Session` passes its `sim.Clock` (`internal/sim/clock.go`), which also schedules message and restart delays. |
| `core.Networker` | `internal/core/quorum.go` | Message delivery. `DirectNetworker` writes to inbox channels without blocking. |
| `core.Observer`, `core.Event` | `internal/core/observer.go` | Every observable change as one flat JSON record. It is the wire format the front end reads, mirrored in `web/src/sim/events.ts`. |
| `SimSource` | `web/src/sim/source.ts` | Where events come from and where commands go: `ServerSource` or `WasmSource`. |
| `ProtocolView` | `web/src/protocols/types.ts`, `web/src/protocols/index.ts`, and one file per view: `raft.ts`, `bully.ts` and `neutral.ts` | What a protocol's events, message kinds and roles mean on the page from the HUD and the scene that draw them. |
| `Theme` | `web/src/scenery/kit.ts` | Scenery, lighting and member styling for one setting. |
| `t()`, dictionaries | `web/src/i18n/index.ts`, `web/src/i18n/zh-Hant.ts`, `web/src/i18n/en.ts` | Player-visible text from the code that shows it: code names a key, and `t()` returns the text in the current language with its `{name}` placeholders filled in. |

The page's language comes from `detectLang` in `web/src/i18n/index.ts`, in this
order: a valid `?lang=` parameter (`zh-Hant` or `en`), then the saved choice,
then the browser's first preferred language (a tag starting with `zh` gives
Traditional Chinese, anything else English).

An event in a member follows one path: with the member's lock held,
`Member.handleLocked` calls one `protocol.Node` method, executes the returned
outputs in order, and reports a status event if the node's status changed. A
start, a message, a timer and a scenario's firing all take it.

### Time in, events out

`internal/core` takes time in through `core.Timer` and reports out through
`core.Observer`. It does not know what is on either side. In a `sim.Session`:

```mermaid
flowchart LR
    subgraph session["sim.Session"]
        ctl["Pause · Resume · SetTimeScale · SetAutoSlow"]
        act["Kill · Revive · SplitVote"]
        clock["sim.Clock"]
        run["run loop"]
        obs["ObserverFunc"]
    end
    subgraph core["internal/core"]
        quorum["Quorum"]
        member["Member × N"]
    end
    ctl --> clock
    act -- "KillMember, ReviveMember, SplitVote" --> quorum
    run -- "NewQuorumWithOptions(clock, observer)" --> quorum
    quorum --> member
    clock -- "core.Timer: timer channels, AfterFunc" --> member
    member -- "OnEvent(e)" --> obs
    obs -- "election_started opens the slow window" --> clock
    quorum -- "Done()" --> run
    obs -- "sink(e)" --> sink["sink<br/>internal/web: SSE hub<br/>cmd/wasm: JavaScript callback"]
    ctl -- "clock events" --> sink
    sink --> fe["front end"]
```

- **Time comes in through `core.Timer`.** A `Session` passes its `sim.Clock`, so
  pausing or slowing the clock pauses or slows every election timeout,
  heartbeat, quorum check and message delay together. `play` passes
  `core.NewRealTimer()` and the core tests pass `MockTimer`; `core` cannot tell
  them apart.
- **A member reacts to time inside `core`.** It reads its own timer channels
  and asks its `protocol.Node` what to do. The one command that makes members
  time out from outside is `Session.SplitVote`: it calls `Quorum.SplitVote`,
  and `core` runs the protocol's `split-vote` scenario, which fires the timers
  under the members' locks. Raft has that scenario; Bully has none, so the
  command does nothing there.
- **Events go out one way, through `core.Observer`.** `core` calls `OnEvent`
  and reads nothing back. The session's `ObserverFunc` forwards each event to
  its sink and drops the events of a cluster it is replacing. Whoever creates
  the session chooses the sink: `internal/web` publishes to its SSE hub, and
  `cmd/wasm` hands JSON to JavaScript. The session sends its own `clock` events
  to the same sink.
- **One event opens a slow window.** After forwarding `election_started`, the
  observer opens a 600 ms window in simulated time, or extends an open one,
  whether or not automatic slow motion is on. The window ends on time or when
  the session replaces the cluster.
- **The switch sets the multiplier.** While a window is open and automatic slow
  motion is on, the slow-motion factor is 3 times the chosen one. Turning the
  switch on or off during a window changes the factor at once.
- **Restarting the cluster does not use events.** The session learns that
  every member has stopped from `Quorum.Done()`, then waits `restartDelay` on
  its clock before it starts a fresh cluster.

## Run modes

Both modes run the same `internal/sim` and `internal/core` code and deliver the
same JSON-encoded `core.Event` values to the same front end. Vite builds the
front end once per mode (`web/vite.config.ts`); `main.ts` picks the source by
build mode.

- **Go server.** `serve` runs `web.Run` (`internal/web/serve.go`). The browser
  reads `GET /api/events` as Server-Sent Events, starting with a snapshot of
  the running cluster, and sends `POST /api/kill`, `/api/revive`,
  `/api/restart`, `/api/pause`, `/api/resume`, `/api/timescale`,
  `/api/autoslow` and `/api/split-vote`.
  `ServerSource` is the client. `--protocol` chooses the protocol when the
  server starts.
- **WebAssembly.** The static site on Cloudflare Pages loads `quorum.wasm`,
  built from `cmd/wasm`, and the simulation runs in the tab. `WasmSource`
  calls `quorumSim.start`, `kill`, `revive`, `restart`, `pause`, `resume`,
  `setTimeScale`, `setAutoSlow` and `splitVote` and receives each event as a
  JSON string. `?protocol=` chooses the protocol when the page loads.

`revive` starts a stopped member again with a new node, if the protocol allows it
and another member is alive. `core` then emits `revived`, followed by the member's
`status` with `alive` true, and the page wakes the member. The protocol decides
what the new node remembers:

- Raft sets `RestoreNode`, because a member that forgot its term and vote could
  vote twice in one term. Its node returns `protocol.Persist` with both whenever
  either changes, ahead of the messages that depend on them. The revived member is
  a follower with that term and vote; its leader, its failure count and a halt are
  not kept. A member that had persisted nothing starts at term 0.
- Bully sets `FreshRevive`, because a node has nothing to remember: it learns the
  coordinator again.

If `RestoreNode` returns an error, the member stays stopped and the error is
logged. The records last as long as the `Quorum`, so a restart begins without them.

On the page, a click on a stopped member sends `revive` where the view's
`canRevive` allows it: `reviveMode` is not `none` and another member is alive. The
mode is `persisted` for Raft, `fresh` for Bully and `none` for the neutral view.

The `play` command uses neither: it logs to the terminal and emits no events. It
takes `--protocol` too.

The simulation clock is described in [`sim-clock/`](https://github.com/Yusa-Personal/quorum-election-simulator/tree/294254ad7f5ff1fe16b641ad89d8bba0b177e17d/docs/sim-clock).

## Raft node roles

This diagram applies to Raft only. Its rules are in
`internal/core/raft/node.go`.

```mermaid
stateDiagram-v2
    [*] --> Follower

    Follower --> Candidate: election timeout
    Candidate --> Candidate: election timeout (new term)
    Candidate --> Leader: votes ≥ Majority()
    Candidate --> Follower: higher term, or valid AppendEntries
    Leader --> Follower: higher term
    Leader --> Follower: quorum check, acks < Majority()

    Follower --> Halted: more than MaxElectionFailures elections
    Candidate --> Halted: more than MaxElectionFailures elections
    Halted --> [*]
```

`Halted` is a flag (`raft.Status.Halted`), not a `raft.Role`: a halted node keeps its
last role but ignores every event. A valid heartbeat or winning an election
resets the failure count. A halted or stopped member that is revived gets a new
node, which starts as `Follower` with the persisted term and vote.

## Bully node roles

This diagram applies to Bully only. Its rules are in
`internal/core/bully/bully.go`.

```mermaid
stateDiagram-v2
    state "Candidate, awaiting answer" as AwaitingAnswer
    state "Candidate, awaiting coordinator" as AwaitingCoordinator

    [*] --> Follower

    Follower --> Follower: Coordinator or Heartbeat from a higher ID
    Follower --> AwaitingAnswer: leader-timeout, or Election, Coordinator or Heartbeat from a lower ID
    Follower --> Leader: leader-timeout, or Election, Coordinator or Heartbeat from a lower ID, when this member has the highest ID

    AwaitingAnswer --> AwaitingCoordinator: Answer from a higher ID
    AwaitingAnswer --> Leader: answer-wait
    AwaitingAnswer --> Follower: Coordinator or Heartbeat from a higher ID

    AwaitingCoordinator --> AwaitingAnswer: coordinator-wait
    AwaitingCoordinator --> Follower: Coordinator or Heartbeat from a higher ID

    Leader --> Follower: Coordinator or Heartbeat from a higher ID
    Leader --> AwaitingAnswer: Coordinator or Heartbeat from a lower ID
    Leader --> Leader: Coordinator or Heartbeat from a lower ID, when this member has the highest ID
```

`Leader` is the coordinator. The two waits are phases of the role `Candidate`:
a member enters the first when it has sent `Election` to every higher ID, and
the second when one of them answers. A member with no higher ID to ask becomes
coordinator while it handles the event that started the election.

An `Election` from a lower ID always gets an `Answer`. It starts an election
only in a follower; a coordinator also replies with `Coordinator` and keeps its
role, and a candidate goes on waiting. The `heartbeat` timer makes the
coordinator send `Heartbeat` and changes no state. Bully never halts.

## Rules and what enforces them

| Rule | Enforced by |
| --- | --- |
| `raft` does not import `core`, `sim` or `web`; `core` does not import `sim` or `web`; `sim` does not import `web`. | Compiler (each would be an import cycle) |
| Domain packages (`internal/core/raft`, `internal/core/bully`) import, of this repository's packages, only `internal/protocol`. | Review only |
| `raft` and `bully` do not use `time`, `math/rand`, `sync` or logging. | Review only |
| A protocol declares at most four timers (`maxTimers` in `internal/core/member.go`). | `NewQuorumWithOptions` panics |
| Each registry name equals its protocol's `Name`. | `internal/protocol/registry/registry_test.go` |
| No Go package imports a package above it in the diagram. | Review only |
| `core.Event` JSON fields (and `omitempty` versus optional) and `EventType` values match `web/src/sim/events.ts`. | `internal/core/event_contract_test.go` |
| For each protocol in the registry, `Roles` and `MessageKinds` equal `ROLES` and `MESSAGE_KINDS` of `web/src/protocols/<name>.ts`, and `REVIVE_MODE` there is `persisted` for a protocol with `RestoreNode`, `fresh` for one with `FreshRevive` and `none` otherwise. No protocol sets both. | `internal/core/event_contract_test.go` |
| For each protocol in the registry, `MessageKinds` equals the kinds that `DescribeMessage` gives the test's sample messages, `Events` equals the events its nodes report in the test's sample run, and each of those is an `EventType`. | `internal/core/event_contract_test.go` |
| Raft's `Roles` equals the values of `raft.Role`. No test compares Bully's `Roles` with what its nodes report. | `internal/core/event_contract_test.go` |
| `web/src` folders import only in the directions of the front-end diagram; so `protocols/` imports only `sim/` and `i18n/`, and only the entry files import it. | `scripts/web-import-direction.test.mjs` |
| `zh-Hant.ts` and `en.ts` have identical keys, the same kind of entry (text or function) per key, and the same placeholders per key. | `scripts/web-i18n.test.mjs` |
| `ServerSource` and `WasmSource` offer the same commands. | Compiler (`tsc`, both implement `SimSource`) |
| `cmd/wasm`'s `quorumSim` matches `QuorumSimApi` in `web/src/sim/source.ts`, and `internal/web` routes match `ServerSource`. | `internal/web/command_contract_test.go` |
| Every theme provides what `Theme` requires. | Compiler (`tsc`) |
| `Observer` implementations are safe for concurrent use and never block. | Review only |

CI (`.github/workflows/ci.yml`) runs both tests: `go test -race ./...` and
`node --test scripts/*.test.mjs`.

## Where to add things

- **A theme.** Add a file under `web/src/scenery/` that exports a `Theme`,
  built from `scene/` parts, and select it in `main.ts` or show it in
  `concepts.ts`. A part that more than one theme needs goes in `scene/`.
- **An event field or type.** Change `core.Event` or the constants in
  `internal/core/observer.go`, then mirror it in `web/src/sim/events.ts`; the
  contract test fails until both sides agree. Emit it from `internal/core`, or,
  for something only the protocol knows, return a `protocol.Notify` with the
  type's string as its `Event`. Handle it in `web/src/sim/state.ts` or
  `main.ts`; its feed line is in the view in `web/src/protocols/`.
- **A command from the UI.** Add a method to `sim.Session`
  (`internal/sim/session.go`), a route in `internal/web/server.go`, a function
  on `quorumSim` in `cmd/wasm/main.go`, and a method on `SimSource` with both
  implementations in `web/src/sim/source.ts`. The UI reaches it through a
  callback such as `HudActions` in `web/src/ui/hud.ts`, wired in `main.ts`.
- **A protocol.**
  1. Add a domain package under `internal/core/` that imports only
     `internal/protocol`. It implements `protocol.Node` and returns a
     `protocol.Protocol`, whose `Roles`, `MessageKinds` and `Events` list every
     value it can produce. A `Countdown` timer is the one the page draws as a
     ring. For a stopped member to start again, set `FreshRevive` if a member that
     forgot everything is safe. Otherwise return `protocol.Persist` ahead of the
     messages that depend on the state, and set `RestoreNode`. Never set both.
  2. Add it to `protocols` in `internal/protocol/registry/registry.go`, under
     its `Name`. `--protocol`, `/api/config` and `quorumSim.start` then accept
     or list it.
  3. Add its view, a `ProtocolView`, in `web/src/protocols/<name>.ts`, and list
     it in `VIEWS` in `index.ts`. `main.ts` then shows it when a cluster of that
     protocol starts. A protocol missing from `VIEWS` gets the neutral view and
     a line in the event log that says so.
  4. Add the view's text to both dictionaries, under keys that start with the
     protocol's id.
  5. Satisfy the contract test (`internal/core/event_contract_test.go`), which
     checks each protocol in the registry by itself. It needs:
     - in the view's file, `export const ROLES = [...];` and
       `export const MESSAGE_KINDS = [...];`, each a plain list of quoted
       strings equal to the protocol's `Roles` and `MessageKinds`, and
       `export const REVIVE_MODE = "..." as const;` with `persisted` if it sets
       `RestoreNode`, `fresh` if it sets `FreshRevive`, or `none`;
     - an entry in the test's `contractSamples` under the protocol's name:
       `messages`, one message of each type, whose kinds must be exactly
       `MessageKinds`, and `run`, which drives nodes until they have reported
       every event in `Events` and no other;
     - for an event name that is new, an `EventType` constant in
       `internal/core/observer.go`, mirrored in `web/src/sim/events.ts`.

     The test does not see a role, kind or event that a node produces outside
     those samples, and it does not compare `Roles` with the nodes, except that
     Raft's must equal the values of `raft.Role`.
- **A Raft rule.** Change `internal/core/raft/node.go` and test it in
  `node_test.go` without goroutines or sleeps. If the rule needs a new
  decision, add an `Output` in `output.go` and turn it into `protocol.Output`
  values in `translate` in `protocol.go`. Only an effect the runtime cannot
  perform yet needs a new `protocol.Output`, executed in `Member.apply` and in
  `internal/engine/engine.go`.
- **A UI string.** Add or change the key in both `web/src/i18n/zh-Hant.ts` and
  `web/src/i18n/en.ts`, and show it with `t()`. Player-visible text never goes
  inline in TypeScript outside `web/src/i18n/`. If a key is missing from one
  dictionary, `scripts/web-i18n.test.mjs` and `npm run build` (`tsc`) fail.
  To check that a change leaves the shown text as it was, use the manual
  harness in `scripts/i18n-replay/`, which CI does not run; see its
  [README](../scripts/i18n-replay/README.md).
