package raoh

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"
)

// deepestAt is p as deep in Lazy decoders as a run goes.
func deepestAt(t *testing.T, p Path) Path {
	t.Helper()
	for range lazyDepthLimit {
		var stop *EvaluationLimitExceededError
		if p, stop = p.enterLazy(); stop != nil {
			t.Fatal(stop)
		}
	}
	return p
}

// Entering a Lazy changes the run, not the location.
func TestAPathOneLazyDeeperIsTheSameLocation(t *testing.T) {
	p := PathOf("a", "b")
	inside := deepestAt(t, p)
	if !p.Equal(inside) || !inside.Equal(p) {
		t.Fatal(inside)
	}
}

// A path made from one a run gave is part of that run, whichever way it was
// made. Append keeps the run of the path appended to, not of the one appended.
func TestAPathMadeFromAnotherKeepsItsRun(t *testing.T) {
	root, below := deepestAt(t, Path{}), deepestAt(t, PathOf("a"))
	for name, p := range map[string]Path{
		"Key":                below.Key("x"),
		"Index":              below.Index(0),
		"Append":             below.Append(PathOf("x")),
		"Append to the root": root.Append(PathOf("x")),
		"Append of the root": below.Append(Path{}),
	} {
		if _, stop := p.enterLazy(); stop == nil {
			t.Error(name)
		}
	}
	if _, stop := (Path{}).Append(below).enterLazy(); stop != nil {
		t.Error("the root appended to took the run of the path appended")
	}
}

// An issue and a stop keep where they are and not how deep the run was there.
func TestAnIssueAndAStopKeepTheirPathWithoutTheRun(t *testing.T) {
	deepest := deepestAt(t, PathOf("a"))
	_, stop := deepest.enterLazy()
	if stop == nil {
		t.Fatal("no stop past the limit")
	}
	for name, p := range map[string]Path{
		"At":     NewIssue("c").At(deepest.Key("b")).Path(),
		"Rebase": NewIssue("c").At(PathOf("b")).Rebase(deepest).Path(),
		"stop":   stop.Path().Key("b"),
	} {
		if p.lazyDepth != 0 || !p.Equal(PathOf("a", "b")) {
			t.Error(name, p.lazyDepth, p)
		}
	}
}

// An object that gathered issues before a field aborts gives the abort alone,
// and neither reads another field nor looks for unknown members after it.
func TestAnObjectGivesAnAbortAloneAndReadsNothingAfterIt(t *testing.T) {
	stop := errors.New("stop")
	var c collector
	read(&c, func(any, *JSONObject, Path) outcome[int] { return invalid[int](NewIssue("c")) }, nil, nil, Path{})
	read(&c, func(any, *JSONObject, Path) outcome[int] { return aborted[int](stop) }, nil, nil, Path{})
	read(&c, func(any, *JSONObject, Path) outcome[int] { t.Error("a field read after the abort"); return succeed(0) }, nil, nil, Path{})
	m, _ := readObject(map[string]any{"z": 0}, Path{})
	c.unknown(m, Path{}, nil)
	if c.issues.Len() != 0 {
		t.Error("unknown members looked for after the abort")
	}
	if o := collected[int](&c); o.err != stop || o.issues.Len() != 0 {
		t.Fatal(o.err, o.issues)
	}
}

// Only the constructors build an outcome and nothing changes one, which keeps
// every outcome to exactly one of its three states.
func TestOnlyTheConstructorsBuildAnOutcome(t *testing.T) {
	constructors := map[string]bool{"succeed": true, "invalid": true, "aborted": true, "failAs": true}
	fields := map[string]bool{"value": true, "issues": true, "err": true}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncDecl:
				return n.Recv != nil || !constructors[n.Name.Name]
			case *ast.CompositeLit:
				if index, ok := n.Type.(*ast.IndexExpr); ok {
					if id, ok := index.X.(*ast.Ident); ok && id.Name == "outcome" {
						t.Errorf("%s: an outcome built outside its constructors", fset.Position(n.Pos()))
					}
				}
			case *ast.AssignStmt:
				for _, lhs := range n.Lhs {
					if sel, ok := lhs.(*ast.SelectorExpr); ok && fields[sel.Sel.Name] {
						t.Errorf("%s: %s of an outcome changed after it was built", fset.Position(lhs.Pos()), sel.Sel.Name)
					}
				}
			}
			return true
		})
	}
}
