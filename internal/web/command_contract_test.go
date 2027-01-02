package web

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// These tests compare the two sides of each command the page sends: the Go functions of
// quorumSim and the routes of NewServer, and their callers in source.ts. They read the
// source files, because cmd/wasm builds only for js/wasm and nothing in Go sees TypeScript.
// Text they cannot read fails the test, so that a rewrite cannot switch a check off.

const (
	wasmPath     = "../../cmd/wasm/main.go"
	serverPath   = "server.go"
	sourceTSPath = "../../web/src/sim/source.ts"
)

// unusedRoutes lists the /api/ routes that the page does not use.
var unusedRoutes = []string{"GET /api/config"}

var (
	tsBlockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	tsLineComment  = regexp.MustCompile(`(?m)(^|\s)//.*$`)
	// A member of an interface starts at an indent of two spaces.
	tsMember = regexp.MustCompile(`^  (?:readonly )?(\w+)\??[(:]`)
	// A deeper indent or a closing bracket continues the member above it.
	tsContinued   = regexp.MustCompile(`^(?:   |  [)}\]])`)
	tsPostName    = regexp.MustCompile(`\bpost\b`)
	tsPostCall    = regexp.MustCompile(`\bpost\(\s*"([^"]+)"\s*(?:,([^;]*?))?,?\s*\);`)
	tsBody        = regexp.MustCompile(`^(?:\w+\s*\?\s*)?\{([^{}]*)\}(?:\s*:\s*undefined)?$`)
	tsBodyField   = regexp.MustCompile(`^(\w+)(?:\s*:\s*[^:]+)?$`)
	tsGetName     = regexp.MustCompile(`\bget\b`)
	tsGetCall     = regexp.MustCompile(`\bget\(\s*"([^"]+)"\s*\);`)
	tsEventSource = regexp.MustCompile(`\bnew EventSource\("([^"]+)"\)`)
)

// readSourceTS returns source.ts without its comments.
func readSourceTS(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(sourceTSPath)
	if err != nil {
		t.Fatalf("read %s: %v", sourceTSPath, err)
	}
	return tsLineComment.ReplaceAllString(tsBlockComment.ReplaceAllString(string(b), ""), "$1")
}

// tsBlock returns the body of the one top-level declaration in src that starts with head.
func tsBlock(t *testing.T, src, head string) string {
	t.Helper()
	m := regexp.MustCompile(`(?ms)^(?:export )?`+regexp.QuoteMeta(head)+` \{\n(.*?)^\}`).FindAllStringSubmatch(src, -1)
	if len(m) != 1 {
		t.Fatalf("%s: found %d declarations `%s { ... }`, want 1", sourceTSPath, len(m), head)
	}
	return m[0][1]
}

// tsMembers returns the names of the members of interface name in src.
func tsMembers(t *testing.T, src, name string) []string {
	t.Helper()
	var out []string
	for _, line := range strings.Split(tsBlock(t, src, "interface "+name), "\n") {
		if strings.TrimSpace(line) == "" || tsContinued.MatchString(line) {
			continue
		}
		m := tsMember.FindStringSubmatch(line)
		if m == nil {
			t.Fatalf("%s: cannot read this line of interface %s: %q", sourceTSPath, name, line)
		}
		out = append(out, m[1])
	}
	if len(out) == 0 {
		t.Fatalf("%s: interface %s has no members", sourceTSPath, name)
	}
	return out
}

// tsPosts returns the JSON fields that ServerSource sends, by the path it posts them to.
func tsPosts(t *testing.T, class string) map[string][]string {
	t.Helper()
	calls := tsPostCall.FindAllStringSubmatch(class, -1)
	if n := len(tsPostName.FindAllString(class, -1)); n == 0 || n != len(calls) {
		t.Fatalf("%s: ServerSource names `post` %d times, but %d of them read as `post(\"<path>\", <body>);`", sourceTSPath, n, len(calls))
	}
	if strings.Contains(class, "fetch(") {
		t.Fatalf("%s: ServerSource calls fetch itself; this test reads only its calls of post", sourceTSPath)
	}
	posts := map[string][]string{}
	for _, c := range calls {
		path, body := c[1], strings.TrimSpace(c[2])
		if _, dup := posts[path]; dup {
			t.Fatalf("%s: ServerSource posts to %s more than once; this test reads one call per route", sourceTSPath, path)
		}
		posts[path] = nil
		if body == "" {
			continue
		}
		m := tsBody.FindStringSubmatch(body)
		if m == nil {
			t.Fatalf("%s: cannot read the body that ServerSource posts to %s: %q", sourceTSPath, path, body)
		}
		for _, field := range strings.Split(strings.TrimSuffix(strings.TrimSpace(m[1]), ","), ",") {
			f := tsBodyField.FindStringSubmatch(strings.TrimSpace(field))
			if f == nil {
				t.Fatalf("%s: cannot read a field of the body that ServerSource posts to %s: %q", sourceTSPath, path, field)
			}
			posts[path] = append(posts[path], f[1])
		}
	}
	return posts
}

// tsGets returns the paths that ServerSource reads with get.
func tsGets(t *testing.T, class string) []string {
	t.Helper()
	calls := tsGetCall.FindAllStringSubmatch(class, -1)
	if n := len(tsGetName.FindAllString(class, -1)); n != len(calls) {
		t.Fatalf("%s: ServerSource names `get` %d times, but %d of them read as `get(\"<path>\");`", sourceTSPath, n, len(calls))
	}
	var paths []string
	for _, c := range calls {
		paths = append(paths, c[1])
	}
	return paths
}

func parseGo(t *testing.T, path string) *ast.File {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	return f
}

// inspect calls f for each node of type N below root.
func inspect[N ast.Node](root ast.Node, f func(N)) {
	ast.Inspect(root, func(n ast.Node) bool {
		if v, ok := n.(N); ok {
			f(v)
		}
		return true
	})
}

func isIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

// goString returns the value of a string literal.
func goString(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	return s, err == nil
}

// goFunc returns the function or method called name in f.
func goFunc(t *testing.T, f *ast.File, path, name string) *ast.FuncDecl {
	t.Helper()
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == name && fd.Body != nil {
			return fd
		}
	}
	t.Fatalf("%s: function %s not found", path, name)
	return nil
}

// goCommands returns the entries of the api map in cmd/wasm/main.go.
func goCommands(t *testing.T) map[string]ast.Expr {
	t.Helper()
	main := goFunc(t, parseGo(t, wasmPath), wasmPath, "main")
	var maps []*ast.CompositeLit
	inspect(main, func(a *ast.AssignStmt) {
		if len(a.Lhs) != 1 || len(a.Rhs) != 1 || !isIdent(a.Lhs[0], "api") {
			return
		}
		if lit, ok := a.Rhs[0].(*ast.CompositeLit); ok {
			maps = append(maps, lit)
		}
	})
	if len(maps) != 1 {
		t.Fatalf("%s: found %d assignments `api := map[string]any{...}`, want 1", wasmPath, len(maps))
	}
	inspect(main, func(x *ast.IndexExpr) {
		if isIdent(x.X, "api") {
			t.Fatalf("%s: main uses api[...]; this test reads only the keys of the map literal", wasmPath)
		}
	})
	out := map[string]ast.Expr{}
	for _, e := range maps[0].Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			t.Fatalf("%s: an entry of the api map has no key", wasmPath)
		}
		key, ok := goString(kv.Key)
		if !ok {
			t.Fatalf("%s: a key of the api map is not a string literal", wasmPath)
		}
		out[key] = kv.Value
	}
	if len(out) == 0 {
		t.Fatalf("%s: the api map is empty", wasmPath)
	}
	return out
}

// goRoutes returns the handlers of the /api/ routes in NewServer, by pattern.
func goRoutes(t *testing.T, f *ast.File) map[string]ast.Expr {
	t.Helper()
	out := map[string]ast.Expr{}
	inspect(goFunc(t, f, serverPath, "NewServer"), func(c *ast.CallExpr) {
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "HandleFunc" && sel.Sel.Name != "Handle") {
			return
		}
		if len(c.Args) != 2 {
			t.Fatalf("%s: a call of %s in NewServer has %d arguments, want 2", serverPath, sel.Sel.Name, len(c.Args))
		}
		pattern, ok := goString(c.Args[0])
		if !ok {
			t.Fatalf("%s: a pattern in NewServer is not a string literal", serverPath)
		}
		if !strings.Contains(pattern, "/api/") {
			return
		}
		if !strings.HasPrefix(pattern, "GET /api/") && !strings.HasPrefix(pattern, "POST /api/") {
			t.Fatalf("%s: route %q is neither `GET /api/...` nor `POST /api/...`", serverPath, pattern)
		}
		out[pattern] = c.Args[1]
	})
	if len(out) == 0 {
		t.Fatalf("%s: NewServer has no /api/ routes", serverPath)
	}
	return out
}

// goBodyFields returns the JSON fields that the handler of route decodes: those of the
// `var x struct{...}` it passes to Decode. It has none when it does not use the body.
func goBodyFields(t *testing.T, f *ast.File, route string, handler ast.Expr) []string {
	t.Helper()
	sel, ok := handler.(*ast.SelectorExpr)
	if !ok {
		t.Fatalf("%s: the handler of route %q is not a method `s.<name>`", serverPath, route)
	}
	fn := goFunc(t, f, serverPath, sel.Sel.Name)

	structs := map[string]*ast.StructType{}
	inspect(fn, func(v *ast.ValueSpec) {
		if st, ok := v.Type.(*ast.StructType); ok {
			for _, n := range v.Names {
				structs[n.Name] = st
			}
		}
	})
	var decoded []*ast.StructType
	bodies := 0
	inspect(fn, func(s *ast.SelectorExpr) {
		if s.Sel.Name == "Body" {
			bodies++
		}
	})
	inspect(fn, func(c *ast.CallExpr) {
		if s, ok := c.Fun.(*ast.SelectorExpr); !ok || s.Sel.Name != "Decode" || len(c.Args) != 1 {
			return
		}
		if ptr, ok := c.Args[0].(*ast.UnaryExpr); ok && ptr.Op == token.AND {
			if id, ok := ptr.X.(*ast.Ident); ok && structs[id.Name] != nil {
				decoded = append(decoded, structs[id.Name])
			}
		}
	})
	if bodies == 0 && len(decoded) == 0 {
		return nil
	}
	if bodies != 1 || len(decoded) != 1 {
		t.Fatalf("%s: cannot read which fields %s, the handler of route %q, decodes: want one use of the body, decoded into a `var x struct{...}`", serverPath, fn.Name.Name, route)
	}
	var out []string
	for _, field := range decoded[0].Fields.List {
		tag := ""
		if field.Tag != nil {
			tag, _ = goString(field.Tag)
		}
		name, _, _ := strings.Cut(reflect.StructTag(tag).Get("json"), ",")
		if name == "" || name == "-" || len(field.Names) != 1 {
			t.Fatalf("%s: a field that %s, the handler of route %q, decodes has no usable json tag", serverPath, fn.Name.Name, route)
		}
		out = append(out, name)
	}
	return out
}

// compareSides reports each name that only one side has. what says what a name is, and
// goIn and tsIn say where each side comes from.
func compareSides(t *testing.T, what, goIn string, goSide []string, tsIn string, tsSide []string) {
	t.Helper()
	for _, n := range goSide {
		if !slices.Contains(tsSide, n) {
			t.Errorf("%s %q: in %s but missing from %s", what, n, goIn, tsIn)
		}
	}
	for _, n := range tsSide {
		if !slices.Contains(goSide, n) {
			t.Errorf("%s %q: in %s but missing from %s", what, n, tsIn, goIn)
		}
	}
}

func sortedKeys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// TestCommandContractWasm compares the functions of quorumSim with QuorumSimApi.
func TestCommandContractWasm(t *testing.T) {
	compareSides(t, "quorumSim command",
		"Go (the api map in "+wasmPath+")", sortedKeys(goCommands(t)),
		"TypeScript (QuorumSimApi in "+sourceTSPath+")", tsMembers(t, readSourceTS(t), "QuorumSimApi"))
}

// TestCommandContractStartOptions compares the options that start reads with SourceOptions.
func TestCommandContractStartOptions(t *testing.T) {
	start, ok := goCommands(t)["start"]
	if !ok {
		t.Fatalf("quorumSim command \"start\": missing from Go (the api map in %s), so its options cannot be compared with SourceOptions in %s", wasmPath, sourceTSPath)
	}
	var options []string
	inspect(start, func(c *ast.CallExpr) {
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Get" || !isIdent(sel.X, "opts") {
			return
		}
		if len(c.Args) == 1 {
			if name, ok := goString(c.Args[0]); ok {
				options = append(options, name)
				return
			}
		}
		t.Fatalf("%s: a call of opts.Get in start has no string literal as its argument", wasmPath)
	})
	uses := 0
	inspect(start, func(id *ast.Ident) {
		if id.Name == "opts" {
			uses++
		}
	})
	// One use is the assignment of opts; each other one must be a call read above.
	if len(options) == 0 || uses != len(options)+1 {
		t.Fatalf("%s: start names opts %d times, but %d of them read as `opts.Get(\"<name>\")`; want all but its assignment", wasmPath, uses, len(options))
	}
	compareSides(t, "option of quorumSim command \"start\"",
		"Go (opts.Get in "+wasmPath+")", options,
		"TypeScript (SourceOptions in "+sourceTSPath+")", tsMembers(t, readSourceTS(t), "SourceOptions"))
}

// A get is read both as a returned and as an awaited call.
func TestCommandContractReadsGets(t *testing.T) {
	got := tsGets(t, `
  a() {
    return get("/api/a");
  }
  async b() {
    const text = await get("/api/b");
    return text;
  }
`)
	if want := []string{"/api/a", "/api/b"}; !slices.Equal(got, want) {
		t.Errorf("tsGets() = %v, want %v", got, want)
	}
}

// TestCommandContractRoutes compares the /api/ routes and the JSON fields of their bodies
// with what ServerSource requests.
func TestCommandContractRoutes(t *testing.T) {
	const goIn, tsIn = "Go (" + serverPath + ")", "TypeScript (ServerSource in " + sourceTSPath + ")"
	server := parseGo(t, serverPath)
	routes := goRoutes(t, server)
	class := tsBlock(t, readSourceTS(t), "class ServerSource implements SimSource")
	posts := tsPosts(t, class)

	streams := tsEventSource.FindAllStringSubmatch(class, -1)
	if len(streams) != 1 || strings.Count(class, "EventSource") != 1 {
		t.Fatalf("%s: ServerSource does not have exactly one `new EventSource(\"<path>\")`", sourceTSPath)
	}
	requested := []string{"GET " + streams[0][1]}
	for _, path := range tsGets(t, class) {
		requested = append(requested, "GET "+path)
	}
	for _, path := range sortedKeys(posts) {
		requested = append(requested, "POST "+path)
	}

	var served []string
	for _, r := range sortedKeys(routes) {
		if !slices.Contains(unusedRoutes, r) || slices.Contains(requested, r) {
			served = append(served, r)
		}
	}
	for _, r := range unusedRoutes {
		if _, ok := routes[r]; !ok {
			t.Errorf("route %q: listed in unusedRoutes but missing from %s", r, goIn)
		}
	}
	compareSides(t, "route", goIn, served, tsIn, requested)

	for _, path := range sortedKeys(posts) {
		route := "POST " + path
		if handler, ok := routes[route]; ok {
			compareSides(t, "route \""+route+"\", JSON field", goIn, goBodyFields(t, server, route, handler), tsIn, posts[path])
		}
	}
}
