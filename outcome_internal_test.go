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

// Only the constructors write an outcome literal, which keeps every outcome
// built to exactly one of its three states. The check reads the source, so it
// sees a literal and nothing else: what keeps an outcome from being changed
// after it is built is the tests of the decoders that hand one on.
func TestOnlyTheConstructorsWriteAnOutcomeLiteral(t *testing.T) {
	constructors := map[string]bool{"succeed": true, "invalid": true, "invalidAll": true, "aborted": true, "failAs": true}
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
						t.Errorf("%s: an outcome literal outside the constructors", fset.Position(n.Pos()))
					}
				}
			}
			return true
		})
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
