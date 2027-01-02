//go:build js && wasm

// Command wasm runs the election simulation inside a browser, so the visualizer can be
// hosted as a static site. It exposes globalThis.quorumSim to JavaScript:
//
//	quorumSim.start({members, timeScale, protocol}, onEvent) // onEvent receives one JSON string per event
//	quorumSim.kill(id)
//	quorumSim.revive(id)                           // Starts a stopped member again, if the protocol allows it
//	quorumSim.restart(members)                     // 0 keeps the current size
//	quorumSim.pause()
//	quorumSim.resume()
//	quorumSim.setTimeScale(n)                      // Chosen factor, clamped to 1-20
//	quorumSim.setAutoSlow(enabled)                 // Automatic slow motion during elections
//	quorumSim.splitVote()                          // Two members time out together
//	quorumSim.checkpoint()                         // Promise of the cluster's durable state as a JSON string
//	quorumSim.restore(json)                        // Promise that resolves once the cluster of that checkpoint runs
//
// protocol is optional: a name from internal/protocol/registry. Without it Raft runs; an
// unknown name also runs Raft, after one console warning.
//
// Before start, checkpoint and restore return a rejected Promise, and every other call except
// start does nothing.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"syscall/js"

	"github.com/Anthya1104/quorum-election-cli/internal/core"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol/registry"
	"github.com/Anthya1104/quorum-election-cli/internal/sim"
	"github.com/sirupsen/logrus"
)

var errNotStarted = errors.New("the simulation has not started")

// promise runs f on a goroutine, off the JS callback, because f may wait for other
// goroutines. The JS Promise it returns settles with the result of f.
func promise(f func() (any, error)) js.Value {
	executor := js.FuncOf(func(this js.Value, args []js.Value) any {
		resolve, reject := args[0], args[1]
		go func() {
			v, err := f()
			if err != nil {
				reject.Invoke(jsError(err))
				return
			}
			resolve.Invoke(v)
		}()
		return nil
	})
	defer executor.Release() // Promise.New has called it by the time it returns
	return js.Global().Get("Promise").New(executor)
}

// rejected returns a JS Promise rejected with err.
func rejected(err error) js.Value {
	return js.Global().Get("Promise").Call("reject", jsError(err))
}

func jsError(err error) js.Value {
	return js.Global().Get("Error").New(err.Error())
}

func main() {
	// The browser console is the only log sink; keep it to problems.
	logrus.SetLevel(logrus.WarnLevel)

	var session *sim.Session

	api := map[string]any{
		"start": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil || len(args) < 2 {
				return nil
			}
			opts, onEvent := args[0], args[1]
			cfg := sim.Config{Members: 5, TimeScale: 3}
			if v := opts.Get("members"); v.Type() == js.TypeNumber {
				cfg.Members = v.Int()
			}
			if v := opts.Get("timeScale"); v.Type() == js.TypeNumber {
				cfg.TimeScale = v.Float()
			}
			if v := opts.Get("protocol"); v.Type() == js.TypeString {
				cfg.Protocol = v.String()
				if _, ok := registry.Lookup(cfg.Protocol); !ok {
					js.Global().Get("console").Call("warn", fmt.Sprintf("quorumSim: unknown protocol %q, running %s", cfg.Protocol, registry.Default))
					cfg.Protocol = registry.Default
				}
			}
			session = sim.New(cfg, func(e core.Event) {
				data, err := json.Marshal(e)
				if err == nil {
					// The session can call this sink for a clock event while it holds its
					// lock s.mu: in Start, in changeClock (Pause, Resume, SetTimeScale,
					// SetAutoSlow), and when the slow window opens or ends (openWindow,
					// endWindowIfDue, run). A synchronous call from onEvent to a quorumSim
					// function whose Session method takes s.mu (pause, resume, setTimeScale,
					// setAutoSlow, restart) would then deadlock; kill, revive, splitVote,
					// checkpoint and restore are safe because they run on a goroutine. JavaScript
					// should defer such calls until onEvent returns, for example with
					// queueMicrotask or setTimeout.
					onEvent.Invoke(string(data))
				}
			})
			session.Start()
			return nil
		}),
		"kill": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil && len(args) > 0 {
				// KillMember logs and locks; run it off the JS callback.
				id := args[0].Int()
				go session.Kill(id)
			}
			return nil
		}),
		"revive": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil && len(args) > 0 {
				// ReviveMember locks and waits for the stopped member's goroutine; run it off
				// the JS callback, like kill.
				id := args[0].Int()
				go session.Revive(id)
			}
			return nil
		}),
		"restart": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil {
				n := 0
				if len(args) > 0 && args[0].Type() == js.TypeNumber {
					n = args[0].Int()
				}
				session.Restart(n)
			}
			return nil
		}),
		"pause": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil {
				session.Pause()
			}
			return nil
		}),
		"resume": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil {
				session.Resume()
			}
			return nil
		}),
		"setTimeScale": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil && len(args) > 0 && args[0].Type() == js.TypeNumber {
				session.SetTimeScale(args[0].Float())
			}
			return nil
		}),
		"setAutoSlow": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil && len(args) > 0 && args[0].Type() == js.TypeBoolean {
				session.SetAutoSlow(args[0].Bool())
			}
			return nil
		}),
		"splitVote": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session != nil {
				// SplitVote takes the quorum lock; run it off the JS callback, like kill.
				go session.SplitVote()
			}
			return nil
		}),
		"checkpoint": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session == nil {
				return rejected(errNotStarted)
			}
			return promise(func() (any, error) {
				cp, err := session.Checkpoint()
				if err != nil {
					return nil, err
				}
				data, err := json.Marshal(cp)
				return string(data), err
			})
		}),
		"restore": js.FuncOf(func(this js.Value, args []js.Value) any {
			if session == nil {
				return rejected(errNotStarted)
			}
			if len(args) == 0 || args[0].Type() != js.TypeString {
				return rejected(errors.New("restore needs a checkpoint as a JSON string"))
			}
			text := args[0].String()
			return promise(func() (any, error) {
				var cp core.Checkpoint
				if err := json.Unmarshal([]byte(text), &cp); err != nil {
					return nil, fmt.Errorf("checkpoint is not valid JSON: %w", err)
				}
				return js.Undefined(), session.Restore(cp)
			})
		}),
	}
	js.Global().Set("quorumSim", js.ValueOf(api))
	js.Global().Call("dispatchEvent", js.Global().Get("Event").New("quorumsim-ready"))

	select {} // Keep the Go runtime alive for callbacks.
}
