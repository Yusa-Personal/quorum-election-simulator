package core

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/Anthya1104/quorum-election-cli/internal/core/bully"
	"github.com/Anthya1104/quorum-election-cli/internal/core/raft"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol"
	"github.com/Anthya1104/quorum-election-cli/internal/protocol/registry"
)

const (
	observerPath   = "observer.go"
	eventsTSPath   = "../../web/src/sim/events.ts"
	protocolsTSDir = "../../web/src/protocols/"
)

var (
	tsUnionBody = `(?s)export type %s =([^;]*);`
	tsQuoted    = regexp.MustCompile(`"([^"]*)"`)
	tsStruct    = regexp.MustCompile(`(?s)export interface SimEvent \{(.*?)\n\}`)
	tsField     = regexp.MustCompile(`(?m)^  (\w+)(\??):`)
)

func readTS(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(eventsTSPath)
	if err != nil {
		t.Fatalf("read %s: %v", eventsTSPath, err)
	}
	return string(b)
}

// tsUnion returns the string members of `export type <name> = "a" | "b";`.
func tsUnion(t *testing.T, src, name string) []string {
	t.Helper()
	m := regexp.MustCompile(strings.Replace(tsUnionBody, "%s", name, 1)).FindStringSubmatch(src)
	if m == nil {
		t.Fatalf("%s: union type %q not found", eventsTSPath, name)
	}
	var out []string
	for _, q := range tsQuoted.FindAllStringSubmatch(m[1], -1) {
		out = append(out, q[1])
	}
	// Anything besides quoted strings, "|" and whitespace means the regex is not reading this union correctly.
	if rest := strings.NewReplacer("|", "", " ", "", "\n", "", "\t", "").Replace(tsQuoted.ReplaceAllString(m[1], "")); rest != "" || len(out) == 0 {
		t.Fatalf("%s: union %q has unparsable content %q", eventsTSPath, name, m[1])
	}
	return out
}

// goConsts returns the string values of const specs in observer.go whose
// declared type is typeName ("" for untyped) and whose name has the given prefix.
func goConsts(t *testing.T, typeName, prefix string) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), observerPath, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", observerPath, err)
	}
	var out []string
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.CONST {
			continue
		}
		for _, s := range gd.Specs {
			vs := s.(*ast.ValueSpec)
			declared := ""
			if id, ok := vs.Type.(*ast.Ident); ok {
				declared = id.Name
			}
			if declared != typeName {
				continue
			}
			for i, n := range vs.Names {
				lit, ok := vs.Values[i].(*ast.BasicLit)
				if !strings.HasPrefix(n.Name, prefix) || !ok || lit.Kind != token.STRING {
					continue
				}
				v, _ := strconv.Unquote(lit.Value)
				out = append(out, v)
			}
		}
	}
	if len(out) == 0 {
		t.Fatalf("%s: no %q constants with prefix %q found", observerPath, typeName, prefix)
	}
	return out
}

func compareSets(t *testing.T, what string, goSide, tsSide []string) {
	t.Helper()
	g, ts := toSet(goSide), toSet(tsSide)
	if missing := diff(g, ts); len(missing) > 0 {
		t.Errorf("%s: in Go (%s) but missing from TypeScript (%s): %v", what, observerPath, eventsTSPath, missing)
	}
	if extra := diff(ts, g); len(extra) > 0 {
		t.Errorf("%s: in TypeScript (%s) but missing from Go (%s): %v", what, eventsTSPath, observerPath, extra)
	}
}

func toSet(s []string) map[string]bool {
	m := map[string]bool{}
	for _, v := range s {
		m[v] = true
	}
	return m
}

func diff(a, b map[string]bool) []string {
	var out []string
	for k := range a {
		if !b[k] {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

func TestEventContractFields(t *testing.T) {
	m := tsStruct.FindStringSubmatch(readTS(t))
	if m == nil {
		t.Fatalf("%s: interface SimEvent not found", eventsTSPath)
	}
	tsOptional := map[string]bool{}
	var tsNames []string
	for _, f := range tsField.FindAllStringSubmatch(m[1], -1) {
		tsNames = append(tsNames, f[1])
		tsOptional[f[1]] = f[2] == "?"
	}
	if len(tsNames) == 0 {
		t.Fatalf("%s: no fields parsed from SimEvent", eventsTSPath)
	}

	goOptional := map[string]bool{}
	var goNames []string
	typ := reflect.TypeOf(Event{})
	for i := 0; i < typ.NumField(); i++ {
		name, opts, _ := strings.Cut(typ.Field(i).Tag.Get("json"), ",")
		if name == "" || name == "-" {
			t.Fatalf("Event.%s has no usable json tag", typ.Field(i).Name)
		}
		goNames = append(goNames, name)
		goOptional[name] = strings.Contains(","+opts+",", ",omitempty,")
	}

	compareSets(t, "SimEvent fields", goNames, tsNames)
	for _, n := range goNames {
		if _, ok := tsOptional[n]; ok && goOptional[n] != tsOptional[n] {
			t.Errorf("field %q: Go omitempty=%v (%s) but TypeScript optional=%v (%s)",
				n, goOptional[n], observerPath, tsOptional[n], eventsTSPath)
		}
	}
}

func TestEventContractEventTypes(t *testing.T) {
	compareSets(t, "EventType", goConsts(t, "EventType", "Event"), tsUnion(t, readTS(t), "EventType"))
}

// tsList returns the strings of `export const <name> = ["a", "b"];` in src, and false when
// src has no such list or it holds anything but quoted strings.
func tsList(src, name string) ([]string, bool) {
	m := regexp.MustCompile(`(?m)^export const ` + name + ` = \[([^\]]*)\];`).FindStringSubmatch(src)
	if m == nil {
		return nil, false
	}
	var out []string
	for _, q := range tsQuoted.FindAllStringSubmatch(m[1], -1) {
		out = append(out, q[1])
	}
	rest := strings.TrimSpace(strings.ReplaceAll(tsQuoted.ReplaceAllString(m[1], ""), ",", ""))
	return out, rest == "" && len(out) > 0
}

// compareLists compares two lists of protocol name as sets. aIn and bIn say where a and b
// come from.
func compareLists(t *testing.T, name, list, aIn string, a []string, bIn string, b []string) {
	t.Helper()
	as, bs := toSet(a), toSet(b)
	if missing := diff(as, bs); len(missing) > 0 {
		t.Errorf("protocol %q, %s: in %s but missing from %s: %v", name, list, aIn, bIn, missing)
	}
	if extra := diff(bs, as); len(extra) > 0 {
		t.Errorf("protocol %q, %s: in %s but missing from %s: %v", name, list, bIn, aIn, extra)
	}
}

// forEachProtocol runs f in a subtest for each protocol of the registry.
func forEachProtocol(t *testing.T, f func(t *testing.T, name string, p *protocol.Protocol)) {
	t.Helper()
	for _, name := range registry.Names() {
		t.Run(name, func(t *testing.T) {
			p, ok := registry.Lookup(name)
			if !ok {
				t.Fatalf("registry.Lookup(%q) found nothing", name)
			}
			f(t, name, p)
		})
	}
}

// tsConst returns the value of `export const <name> = "<value>" as const;` in src, and false
// for ok when src has no such constant.
func tsConst(src, name string) (value string, ok bool) {
	m := regexp.MustCompile(`(?m)^export const ` + name + ` = "([^"]*)" as const;`).FindStringSubmatch(src)
	if m == nil {
		return "", false
	}
	return m[1], true
}

// reviveMode returns how a stopped member of p comes back, as ReviveMode in
// web/src/protocols/types.ts names it, and fails the test when p sets both ways.
func reviveMode(t *testing.T, p *protocol.Protocol) string {
	t.Helper()
	switch {
	case p.FreshRevive && p.RestoreNode != nil:
		t.Fatalf("protocol %q sets both FreshRevive and RestoreNode", p.Name)
	case p.FreshRevive:
		return "fresh"
	case p.RestoreNode != nil:
		return "persisted"
	}
	return "none"
}

// TestProtocolContractViews compares each protocol's Roles, MessageKinds and revive mode
// with the constants of its view in web/src/protocols.
func TestProtocolContractViews(t *testing.T) {
	forEachProtocol(t, func(t *testing.T, name string, p *protocol.Protocol) {
		path := protocolsTSDir + name + ".ts"
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("protocol %q, ROLES, MESSAGE_KINDS and REVIVE_MODE: read %s: %v", name, path, err)
		}
		for _, l := range []struct {
			goName, tsName string
			goSide         []string
		}{
			{"Roles", "ROLES", p.Roles},
			{"MessageKinds", "MESSAGE_KINDS", p.MessageKinds},
		} {
			tsSide, ok := tsList(string(src), l.tsName)
			if !ok {
				t.Errorf("protocol %q, %s: no list of strings `export const %s = [...];` in %s", name, l.tsName, l.tsName, path)
				continue
			}
			compareLists(t, name, l.tsName, "Go (Protocol."+l.goName+")", l.goSide, "TypeScript ("+path+")", tsSide)
		}
		want := reviveMode(t, p)
		if mode, ok := tsConst(string(src), "REVIVE_MODE"); !ok {
			t.Errorf("protocol %q, REVIVE_MODE: no `export const REVIVE_MODE = \"...\" as const;` in %s", name, path)
		} else if mode != want {
			t.Errorf("protocol %q, REVIVE_MODE: Go (Protocol.FreshRevive and RestoreNode) is %q but TypeScript (%s) is %q", name, want, path, mode)
		}
	})
}

// contractSample is what the contract test needs to know of a protocol to see the values
// it produces.
type contractSample struct {
	// messages holds one message of each of the protocol's message types.
	messages []protocol.Message
	// run drives nodes made by newNode until they have reported every event the protocol
	// has, and returns all their outputs.
	run func(newNode func(id int, members []int) protocol.Node) []protocol.Output
}

// contractSamples has one entry per protocol of the registry, by name.
var contractSamples = map[string]contractSample{
	"bully": {
		messages: []protocol.Message{
			{Type: bully.MsgElection},
			{Type: bully.MsgAnswer},
			{Type: bully.MsgCoordinator},
			{Type: bully.MsgHeartbeat},
		},
		run: runBullyContract,
	},
	"raft": {
		messages: []protocol.Message{
			{Type: raft.MsgRequestVote, Payload: raft.RequestVoteArgs{}},
			{Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{}},
			{Type: raft.MsgAppendEntries, Payload: raft.AppendEntriesArgs{}},
			{Type: raft.MsgAppendEntriesReply, Payload: raft.AppendEntriesReply{}},
		},
		run: runRaftContract,
	},
}

// runBullyContract lets member 1 of three start an election, become coordinator without an
// answer, and then follow member 2.
func runBullyContract(newNode func(id int, members []int) protocol.Node) []protocol.Output {
	node := newNode(1, []int{0, 1, 2})
	outs := node.OnTimer(bully.TimerLeaderTimeout)
	outs = append(outs, node.OnTimer(bully.TimerAnswerWait)...)
	return append(outs, node.OnMessage(protocol.Message{From: 2, To: 1, Type: bully.MsgCoordinator})...)
}

// runRaftContract lets member 0 win an election with member 1's vote and lose its quorum,
// and member 2 fail elections until it halts.
func runRaftContract(newNode func(id int, members []int) protocol.Node) []protocol.Output {
	members := []int{0, 1, 2}
	leader, voter, loner := newNode(0, members), newNode(1, members), newNode(2, members)

	outs := leader.OnTimer(raft.TimerElection)
	outs = append(outs, voter.OnMessage(protocol.Message{From: 0, To: 1, Type: raft.MsgRequestVote, Payload: raft.RequestVoteArgs{Term: 1, CandidateID: 0}})...)
	outs = append(outs, leader.OnMessage(protocol.Message{From: 1, To: 0, Type: raft.MsgRequestVoteReply, Payload: raft.RequestVoteReply{Term: 1, VoteGranted: true}})...)
	outs = append(outs, leader.OnTimer(raft.TimerQuorumCheck)...)
	for i := 0; i <= raft.MaxElectionFailures; i++ {
		outs = append(outs, loner.OnTimer(raft.TimerElection)...)
	}
	return outs
}

// contractSampleOf returns the samples of protocol name and fails the test when it has none.
func contractSampleOf(t *testing.T, name string) contractSample {
	t.Helper()
	s, ok := contractSamples[name]
	if !ok || len(s.messages) == 0 || s.run == nil {
		t.Fatalf("protocol %q is in the registry but has no samples: add its messages and run to contractSamples", name)
	}
	return s
}

// TestProtocolContractMessageKinds checks that DescribeMessage gives the declared kinds.
func TestProtocolContractMessageKinds(t *testing.T) {
	forEachProtocol(t, func(t *testing.T, name string, p *protocol.Protocol) {
		var kinds []string
		for _, msg := range contractSampleOf(t, name).messages {
			kinds = append(kinds, p.DescribeMessage(msg).Kind)
		}
		compareLists(t, name, "MessageKinds", "Protocol.MessageKinds", p.MessageKinds, "the kinds DescribeMessage returns", kinds)
	})
}

// TestProtocolContractEvents checks that the nodes report the declared events, and that
// each is an EventType.
func TestProtocolContractEvents(t *testing.T) {
	eventTypes := toSet(goConsts(t, "EventType", "Event"))
	forEachProtocol(t, func(t *testing.T, name string, p *protocol.Protocol) {
		var events []string
		for _, out := range contractSampleOf(t, name).run(p.NewNode) {
			if n, ok := out.(protocol.Notify); ok {
				events = append(events, n.Event)
			}
		}
		compareLists(t, name, "Events", "Protocol.Events", p.Events, "the events its nodes report", events)
		if unknown := diff(toSet(p.Events), eventTypes); len(unknown) > 0 {
			t.Errorf("protocol %q, Events: no EventType constant in %s has the value: %v", name, observerPath, unknown)
		}
	})
}

func TestProtocolContractRaftRoles(t *testing.T) {
	// raft.Role is an iota enum whose String() returns "Unknown" past the last role.
	var roles []string
	for r := raft.Role(0); r.String() != "Unknown"; r++ {
		roles = append(roles, r.String())
	}
	compareLists(t, "raft", "Roles", "Protocol.Roles", raft.Protocol().Roles, "the values of raft.Role", roles)
}
