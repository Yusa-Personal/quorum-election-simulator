package engine

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
)

// stub is a node made of functions; a nil one returns no outputs. It reports every call
// after Start with a Notify, so the trace shows when each event reached the node.
type stub struct {
	id        int
	start     func() []protocol.Output
	onMessage func(protocol.Message) []protocol.Output
	onTimer   func(protocol.TimerName) []protocol.Output
}

func (s *stub) Start() []protocol.Output {
	if s.start == nil {
		return nil
	}
	return s.start()
}

func (s *stub) OnMessage(msg protocol.Message) []protocol.Output {
	outs := []protocol.Output{protocol.Notify{Event: "got " + string(msg.Type)}}
	if s.onMessage != nil {
		outs = append(outs, s.onMessage(msg)...)
	}
	return outs
}

func (s *stub) OnTimer(name protocol.TimerName) []protocol.Output {
	outs := []protocol.Output{protocol.Notify{Event: "fired " + string(name)}}
	if s.onTimer != nil {
		outs = append(outs, s.onTimer(name)...)
	}
	return outs
}

func (s *stub) Status() protocol.Status { return protocol.Status{ID: s.id} }

func stubProtocol(newNode func(id int) *stub, timers ...protocol.TimerSpec) *protocol.Protocol {
	return &protocol.Protocol{Name: "stub", Timers: timers, NewNode: func(id int, _ []int) protocol.Node {
		s := newNode(id)
		s.id = id
		return s
	}}
}

func set(name protocol.TimerName) protocol.Output    { return protocol.SetTimer{Name: name} }
func cancel(name protocol.TimerName) protocol.Output { return protocol.CancelTimer{Name: name} }
func outputs(outs ...protocol.Output) func() []protocol.Output {
	return func() []protocol.Output { return outs }
}
func send(from, to int, typ protocol.MessageType) protocol.Output {
	return protocol.Send{Msg: protocol.Message{From: from, To: to, Type: typ}}
}

func mustRun(t *testing.T, cfg Config) Trace {
	t.Helper()
	trace, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return trace
}

// calls lists the Notify and stop records of trace as "time member what".
func calls(trace Trace) []string {
	var res []string
	for _, r := range trace {
		switch r.Kind {
		case Notified:
			res = append(res, fmt.Sprintf("%d %d %s", r.AtMs, r.Member, r.Notify.Event))
		case Stopped:
			res = append(res, fmt.Sprintf("%d %d stopped", r.AtMs, r.Member))
		}
	}
	return res
}

func checkCalls(t *testing.T, trace Trace, want ...string) {
	t.Helper()
	if got := calls(trace); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func fixed(name protocol.TimerName, ms int64) protocol.TimerSpec {
	return protocol.TimerSpec{Name: name, MinMs: ms, MaxMs: ms}
}

func TestCancelledTimerNeverReachesNode(t *testing.T) {
	proto := stubProtocol(func(int) *stub {
		return &stub{
			start: outputs(set("cancel"), set("victim"), set("same-instant")),
			onTimer: func(name protocol.TimerName) []protocol.Output {
				if name == "cancel" {
					return []protocol.Output{cancel("victim"), cancel("same-instant")}
				}
				return nil
			},
		}
	}, fixed("cancel", 100), fixed("victim", 200), fixed("same-instant", 100))
	checkCalls(t, mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 1000}), "100 0 fired cancel")
}

func TestReplacedTimerFiresOnceAtItsNewTime(t *testing.T) {
	proto := stubProtocol(func(int) *stub {
		return &stub{
			start: outputs(set("again"), set("timer")),
			onTimer: func(name protocol.TimerName) []protocol.Output {
				if name == "again" {
					return []protocol.Output{set("timer")}
				}
				return nil
			},
		}
	}, fixed("again", 100), fixed("timer", 150))
	checkCalls(t, mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 1000}), "100 0 fired again", "250 0 fired timer")
}

// A timer that was cancelled and set again must not take the fire of its first arming.
func TestTimerSetAgainAfterCancelIgnoresOldFire(t *testing.T) {
	proto := stubProtocol(func(int) *stub {
		return &stub{
			start: outputs(set("again"), set("timer")),
			onTimer: func(name protocol.TimerName) []protocol.Output {
				if name == "again" {
					return []protocol.Output{cancel("timer"), set("timer")}
				}
				return nil
			},
		}
	}, fixed("again", 100), fixed("timer", 150))
	checkCalls(t, mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 1000}), "100 0 fired again", "250 0 fired timer")
}

func TestPeriodicTimerRepeatsUntilCancelled(t *testing.T) {
	tick := protocol.TimerSpec{Name: "tick", MinMs: 100, MaxMs: 100, Periodic: true}

	t.Run("by another timer", func(t *testing.T) {
		proto := stubProtocol(func(int) *stub {
			return &stub{
				start: outputs(set("tick"), set("end")),
				onTimer: func(name protocol.TimerName) []protocol.Output {
					if name == "end" {
						return []protocol.Output{cancel("tick")}
					}
					return nil
				},
			}
		}, tick, fixed("end", 350))
		trace := mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 1000})
		checkCalls(t, trace, "100 0 fired tick", "200 0 fired tick", "300 0 fired tick", "350 0 fired end")

		sets := 0
		for _, r := range trace {
			if r.Kind == TimerSet && r.Timer == "tick" {
				sets++
			}
		}
		if sets != 1 {
			t.Errorf("%d timer_set records for the periodic timer, want 1: re-arming is no output", sets)
		}
	})

	t.Run("in its own call", func(t *testing.T) {
		proto := stubProtocol(func(int) *stub {
			fires := 0
			return &stub{start: outputs(set("tick")), onTimer: func(protocol.TimerName) []protocol.Output {
				if fires++; fires == 2 {
					return []protocol.Output{cancel("tick")}
				}
				return nil
			}}
		}, tick)
		checkCalls(t, mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 1000}), "100 0 fired tick", "200 0 fired tick")
	})

	t.Run("a set in its own call replaces the re-arming", func(t *testing.T) {
		proto := stubProtocol(func(int) *stub {
			return &stub{start: outputs(set("tick")), onTimer: func(protocol.TimerName) []protocol.Output {
				return []protocol.Output{set("tick")}
			}}
		}, tick)
		checkCalls(t, mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 350}), "100 0 fired tick", "200 0 fired tick", "300 0 fired tick")
	})
}

func TestRandomDurationsStayInRange(t *testing.T) {
	proto := stubProtocol(func(int) *stub {
		return &stub{start: outputs(set("once"), set("tick")), onTimer: func(name protocol.TimerName) []protocol.Output {
			if name == "once" {
				return []protocol.Output{set("once")}
			}
			return nil
		}}
	},
		protocol.TimerSpec{Name: "once", MinMs: 10, MaxMs: 14},
		protocol.TimerSpec{Name: "tick", MinMs: 20, MaxMs: 24, Periodic: true})
	trace := mustRun(t, Config{Protocol: proto, Members: 1, Seed: 1, EndMs: 20000})

	once, tick := map[int64]bool{}, map[int64]bool{}
	var lastTick int64
	for _, r := range trace {
		if r.Kind == TimerSet && r.Timer == "once" {
			once[r.DurationMs] = true
		}
		// The periodic timer draws again for every interval.
		if r.Kind == Notified && r.Notify.Event == "fired tick" {
			tick[r.AtMs-lastTick] = true
			lastTick = r.AtMs
		}
	}
	if want := map[int64]bool{10: true, 11: true, 12: true, 13: true}; !reflect.DeepEqual(once, want) {
		t.Errorf("durations of [10, 14): %v, want each of 10 to 13", once)
	}
	if want := map[int64]bool{20: true, 21: true, 22: true, 23: true}; !reflect.DeepEqual(tick, want) {
		t.Errorf("intervals of [20, 24): %v, want each of 20 to 23", tick)
	}
}

func TestFixedDurationIsExactAndDrawsNothing(t *testing.T) {
	run := func(first ...protocol.Output) map[protocol.TimerName]int64 {
		proto := stubProtocol(func(int) *stub {
			return &stub{start: outputs(append(first, set("random"))...)}
		}, fixed("fixed", 70), protocol.TimerSpec{Name: "random", MinMs: 0, MaxMs: 1 << 40})
		got := map[protocol.TimerName]int64{}
		for _, r := range mustRun(t, Config{Protocol: proto, Members: 1, Seed: 9, LatencyMinMs: 5, LatencyMaxMs: 5}) {
			if r.Kind == TimerSet {
				got[r.Timer] = r.DurationMs
			}
		}
		return got
	}
	alone, after := run(), run(set("fixed"), send(0, 0, "fixed-latency"))
	if after["fixed"] != 70 {
		t.Errorf("fixed duration %d, want 70", after["fixed"])
	}
	if alone["random"] != after["random"] {
		t.Errorf("the next draw is %d after fixed durations and %d without them: they drew a value", after["random"], alone["random"])
	}
}

func TestSameTimeEventsRunInQueueOrder(t *testing.T) {
	proto := stubProtocol(func(id int) *stub {
		if id == 2 {
			return &stub{}
		}
		s := &stub{start: outputs(set("t"), send(id, 2, protocol.MessageType(fmt.Sprintf("a%d", id))), send(id, 2, protocol.MessageType(fmt.Sprintf("b%d", id))))}
		return s
	}, fixed("t", 100))
	trace := mustRun(t, Config{
		Protocol: proto, Members: 3, LatencyMinMs: 100, LatencyMaxMs: 100, EndMs: 1000,
		// Queued before the members start, so it runs before their timers and messages.
		Stops: []Stop{{AtMs: 100, Member: 1}},
	})
	checkCalls(t, trace, "100 1 stopped", "100 0 fired t", "100 2 got a0", "100 2 got b0", "100 2 got a1", "100 2 got b1")
}

func TestStoppedMemberHandlesNothing(t *testing.T) {
	tick := protocol.TimerSpec{Name: "tick", MinMs: 100, MaxMs: 100, Periodic: true}
	// Both members tick, and each tick sends a message to the other.
	node := func(id int) *stub {
		return &stub{start: outputs(set("tick")), onTimer: func(protocol.TimerName) []protocol.Output {
			return []protocol.Output{send(id, 1-id, "m")}
		}}
	}

	t.Run("stop", func(t *testing.T) {
		trace := mustRun(t, Config{
			Protocol: stubProtocol(node, tick), Members: 2, LatencyMinMs: 50, LatencyMaxMs: 50, EndMs: 300,
			Stops: []Stop{{AtMs: 120, Member: 1}, {AtMs: 130, Member: 1}},
		})
		// Member 1 sent a message at 100, before it stopped; it still arrives.
		checkCalls(t, trace, "100 0 fired tick", "100 1 fired tick", "120 1 stopped", "150 0 got m", "200 0 fired tick", "300 0 fired tick")
	})

	t.Run("stop at time 0", func(t *testing.T) {
		trace := mustRun(t, Config{Protocol: stubProtocol(node, tick), Members: 2, EndMs: 100, Stops: []Stop{{Member: 1}}})
		checkCalls(t, trace, "0 1 stopped", "100 0 fired tick")
	})

	t.Run("halt", func(t *testing.T) {
		halting := func(id int) *stub {
			s := node(id)
			if id == 1 {
				s.onTimer = func(protocol.TimerName) []protocol.Output {
					return []protocol.Output{send(1, 0, "last"), protocol.Halt{}, send(1, 0, "after"), protocol.Notify{Event: "after"}}
				}
			}
			return s
		}
		trace := mustRun(t, Config{Protocol: stubProtocol(halting, tick), Members: 2, LatencyMinMs: 50, LatencyMaxMs: 50, EndMs: 250})
		checkCalls(t, trace, "100 0 fired tick", "100 1 fired tick", "100 1 stopped", "150 0 got last", "200 0 fired tick")
	})
}

func TestCancelRecords(t *testing.T) {
	proto := stubProtocol(func(int) *stub {
		return &stub{start: outputs(cancel("plain"), cancel("countdown"), set("plain"), cancel("plain"))}
	}, fixed("plain", 10), protocol.TimerSpec{Name: "countdown", MinMs: 10, MaxMs: 10, Countdown: true})
	got := string(mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 100}).Encode())
	want := "0 0 timer_cancelled timer=\"countdown\"\n" +
		"0 0 timer_set timer=\"plain\" duration=10\n" +
		"0 0 timer_cancelled timer=\"plain\"\n"
	if got != want {
		t.Errorf("got\n%swant\n%s", got, want)
	}
}

func TestEndTime(t *testing.T) {
	tick := protocol.TimerSpec{Name: "tick", MinMs: 100, MaxMs: 100, Periodic: true}
	proto := stubProtocol(func(int) *stub { return &stub{start: outputs(set("tick"))} }, tick)
	checkCalls(t, mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 200}), "100 0 fired tick", "200 0 fired tick")
	checkCalls(t, mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 199}), "100 0 fired tick")
}

func TestMessageToUnknownMemberIsLost(t *testing.T) {
	proto := stubProtocol(func(int) *stub { return &stub{start: outputs(send(0, 7, "m"), send(0, -1, "m"))} })
	if trace := mustRun(t, Config{Protocol: proto, Members: 1, EndMs: 10}); len(trace) != 2 {
		t.Errorf("trace %+v, want the two sends only", trace)
	}
}

func TestInvalidConfig(t *testing.T) {
	proto := stubProtocol(func(int) *stub { return &stub{} })
	for name, cfg := range map[string]Config{
		"no protocol":         {Members: 1},
		"no members":          {Protocol: proto},
		"negative latency":    {Protocol: proto, Members: 1, LatencyMinMs: -1},
		"reversed latency":    {Protocol: proto, Members: 1, LatencyMinMs: 2, LatencyMaxMs: 1},
		"negative end":        {Protocol: proto, Members: 1, EndMs: -1},
		"stop before start":   {Protocol: proto, Members: 1, Stops: []Stop{{AtMs: -1}}},
		"stop of no member":   {Protocol: proto, Members: 1, Stops: []Stop{{Member: 1}}},
		"negative duration":   {Protocol: stubProtocol(nil, fixed("t", -1)), Members: 1},
		"periodic at no time": {Protocol: stubProtocol(nil, protocol.TimerSpec{Name: "t", Periodic: true}), Members: 1},
	} {
		if _, err := Run(cfg); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestUnknownTimerPanics(t *testing.T) {
	proto := stubProtocol(func(int) *stub { return &stub{start: outputs(set("missing"))} })
	defer func() {
		if recover() == nil {
			t.Fatal("no panic for a timer the protocol does not declare")
		}
	}()
	_, _ = Run(Config{Protocol: proto, Members: 1})
}

func TestRevivalLifecycle(t *testing.T) {
	starts := 0
	p := stubProtocol(func(id int) *stub {
		return &stub{start: func() []protocol.Output { starts++; return []protocol.Output{set("tick")} }}
	}, fixed("tick", 10))
	cfg := Config{Members: 1, Protocol: p, EndMs: 12, Stops: []Stop{{0, 0}}, Revives: []Revive{{0, 0}, {1, 0}}}
	if tr := mustRun(t, cfg); len(tr) != 1 || starts != 0 {
		t.Fatal(tr)
	}
	p.FreshRevive = true
	if tr := mustRun(t, cfg); starts != 1 || tr[0].Kind != Stopped || tr[1].Kind != Revived {
		t.Fatal(tr)
	}
	cfg.Stops[0].AtMs = 2
	cfg.Revives = []Revive{{3, 0}}
	for _, r := range mustRun(t, cfg) {
		if r.Kind == Notified {
			t.Fatalf("stale timer: %+v", r)
		}
	}
	p.RestoreNode = func(int, []int, []byte) (protocol.Node, error) { return nil, fmt.Errorf("bad state") }
	if _, err := Run(cfg); err == nil {
		t.Fatal("lost restore error")
	}
	for _, v := range []Revive{{-1, 0}, {1, -1}, {1, 1}} {
		cfg.Revives = []Revive{v}
		if cfg.validate() == nil {
			t.Errorf("accepted %+v", v)
		}
	}
}

func TestPersistenceSurvivesHalt(t *testing.T) {
	state := []byte{7}
	p := stubProtocol(func(id int) *stub {
		return &stub{start: outputs(protocol.Persist{State: state}, send(0, 0, "test"), protocol.Halt{})}
	})
	restores := 0
	p.RestoreNode = func(id int, ids []int, data []byte) (protocol.Node, error) {
		restores++
		state[0] = 0
		if data[0] != 7 {
			t.Fatal("state aliased")
		}
		data[0] = 9
		return &stub{start: outputs(protocol.Halt{})}, nil
	}
	tr := mustRun(t, Config{Members: 1, Protocol: p, EndMs: 2, Revives: []Revive{{1, 0}, {2, 0}}})
	if restores != 2 || tr[0].Kind != Persisted || tr[0].State[0] != 7 || tr[1].Kind != MessageSent || tr[3].Kind != Revived {
		t.Fatal(tr)
	}
}
