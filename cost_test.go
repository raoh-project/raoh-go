package raoh_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/raoh-project/raoh-go"
)

// linearInTime fails t unless run(30n) takes less than 300 times what run(n)
// does. A step linear in n takes 30 times as long, and up to about four times
// that where 30n no longer fits in a cache that n fits in; one that goes over
// what it has done each time takes about 900. Allocations, which this package
// counts where it can, do not see a loop that reads without allocating, so
// this times; the least of three runs of each stands, so that a pause of the
// machine's does not decide it.
func linearInTime(t *testing.T, what string, n int, run func(n int)) {
	t.Helper()
	least := func(n int) time.Duration {
		best := time.Duration(math.MaxInt64)
		for range 3 {
			start := time.Now()
			run(n)
			best = min(best, time.Since(start))
		}
		return best
	}
	if few, many := least(n), least(30*n); many > 300*few {
		t.Errorf("%s: %v for %d, %v for %d", what, few, n, many, 30*n)
	}
}

// What making an issue costs does not grow with how many there are: on the paths where an issue
// is made for each element or member, and where issues are written out, the allocations for each
// issue are held to a bound, and are no more for ten times the issues. Counted in allocations,
// which do not vary from run to run as time does; a step that renders a path to look one up, a
// list that copies itself as it grows or a resource made afresh for each issue shows here.
func TestEachIssueCostsTheSameWhateverTheCount(t *testing.T) {
	strict := raoh.Strict(raoh.Object(raoh.Fields().Field("a", raoh.Int())).Map(func(a int) int { return a }), "a")
	list := raoh.List(raoh.Int())
	for _, each := range []struct {
		name  string
		most  float64
		input func(n int) func()
	}{
		{"a list whose every element fails", 18, func(n int) func() {
			text := []byte("[" + strings.TrimSuffix(strings.Repeat(`"x",`, n), ",") + "]")
			return func() { raoh.DecodeJSON(text, list) }
		}},
		{"a Strict around an object of unknown members", 10, func(n int) func() {
			var sb strings.Builder
			sb.WriteString(`{"a":1`)
			for i := range n {
				fmt.Fprintf(&sb, `,"k%d":1`, i)
			}
			sb.WriteString("}")
			text := []byte(sb.String())
			return func() { raoh.DecodeJSON(text, strict) }
		}},
		{"rendering the issues", 10, func(n int) func() {
			_, err := raoh.DecodeJSON([]byte("["+strings.TrimSuffix(strings.Repeat(`"x",`, n), ",")+"]"), list)
			is := err.(*raoh.Issues)
			return func() { is.Render(raoh.English) }
		}},
	} {
		per := func(n int) float64 { return testing.AllocsPerRun(1, each.input(n)) / float64(n) }
		few, many := per(100), per(1000)
		if few > each.most || many > each.most || many > few*1.2+1 {
			t.Errorf("%s: %.1f allocations an issue for 100, %.1f for 1000, at most %.0f", each.name, few, many, each.most)
		}
	}
}

// A path is written as a JSON Pointer in allocations that grow with its depth, not with each
// segment's escaping.
func TestWritingAPathCostsItsDepth(t *testing.T) {
	for _, p := range []raoh.Path{raoh.PathOf("a", "b", "c", "d"), raoh.PathOf("a/b", "c~d", "e", "f")} {
		if n := testing.AllocsPerRun(10, func() { _ = p.String() }); n > 7 {
			t.Errorf("%s: %.0f allocations", p, n)
		}
	}
}
