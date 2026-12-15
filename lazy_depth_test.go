package raoh_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/raoh-project/raoh-go"
)

// The tests the Raoh Specification's evaluation.md asks of an implementation
// that provides Lazy.

const lazyLimit = 128

// lazyTree is a Lazy of tree, counting in supplied each time it calls its
// function.
func lazyTree(supplied *int) raoh.Decoder[any, int] {
	return raoh.Lazy(func() raoh.Decoder[any, int] {
		*supplied++
		return tree(supplied)
	})
}

// tree decodes a tree as a decoder written for real input does: through an
// object, its children field and a list, to a Lazy. It gives how many levels
// deep the tree goes.
func tree(supplied *int) raoh.Decoder[any, int] {
	return raoh.Object(raoh.Fields().
		Field("children", raoh.List(lazyTree(supplied))),
	).Map(func(children []int) int {
		return 1 + slices.Max(append(children, 0))
	})
}

// node is a tree whose root has children as its subtrees.
func node(children ...any) map[string]any {
	return map[string]any{"children": children}
}

// chain is a tree of levels nodes below the root, each the only child of the
// one above, built as a value so that no JSON reader's bound is in the way.
func chain(levels int) map[string]any {
	t := node()
	for range levels {
		t = node(t)
	}
	return t
}

// lazyAt is the path of the Lazy that decodes the node levels below the root of
// a chain.
func lazyAt(levels int) raoh.Path {
	var p raoh.Path
	for range levels {
		p = p.Key("children").Index(0)
	}
	return p
}

// stopIn is the stop err holds, failing t when err is not one or also holds
// issues.
func stopIn(t *testing.T, err error) *raoh.EvaluationLimitExceededError {
	t.Helper()
	stop, ok := errors.AsType[*raoh.EvaluationLimitExceededError](err)
	if !ok {
		t.Fatalf("not a stop: %v", err)
	}
	if _, ok := errors.AsType[*raoh.Issues](err); ok {
		t.Fatalf("a stop taken for issues: %v", err)
	}
	return stop
}

func TestATreeAsDeepAsTheLimitIsDecodedAndOneLevelDeeperStopsWithoutCallingTheLazyItDidNotEnter(t *testing.T) {
	var supplied int
	d := tree(&supplied)

	_, err := d.Decode(chain(lazyLimit + 1))
	stop := stopIn(t, err)
	if stop.Limit() != lazyLimit || !stop.Path().Equal(lazyAt(lazyLimit+1)) {
		t.Fatal(stop.Limit(), stop.Path())
	}
	if want := "raoh: a run would go deeper than 128 lazy decoders at " + lazyAt(lazyLimit+1).String(); stop.Error() != want {
		t.Fatal(stop.Error())
	}
	// The Lazy calls its function once for each level it entered.
	if supplied != lazyLimit {
		t.Fatal(supplied)
	}

	// The run that stopped leaves nothing behind for the next.
	if v, err := d.Decode(chain(lazyLimit)); err != nil || v != lazyLimit+1 {
		t.Fatal(v, err)
	}
}

func TestALazyThatIsItsOwnDecoderStops(t *testing.T) {
	var self raoh.Decoder[any, string]
	self = raoh.Lazy(func() raoh.Decoder[any, string] { return self })

	_, err := self.Decode("x")
	stop := stopIn(t, err)
	if !stop.Path().IsRoot() || stop.Error() != "raoh: a run would go deeper than 128 lazy decoders at the root" {
		t.Fatal(stop.Path(), stop.Error())
	}

	// The message writes a member name as Issue.String does; Path keeps it as it is.
	_, err = raoh.Dict(self).Decode(map[string]any{"a\nb\\c:": "x"})
	stop = stopIn(t, err)
	if !stop.Path().Equal(raoh.PathOf("a\nb\\c:")) || stop.Error() != `raoh: a run would go deeper than 128 lazy decoders at /a\nb\\c\u{3a}` {
		t.Fatal(stop.Path(), stop.Error())
	}
}

func TestARunStoppedAfterIssuesInsideFallbackStaysStopped(t *testing.T) {
	var supplied, fallbacks int
	d := raoh.Object(raoh.Fields().Field("a", raoh.Int()).Field("b", tree(&supplied))).
		Map(func(a, b int) int { return a + b }).
		FallbackFunc(func(raoh.Issues) int { fallbacks++; return -1 })

	_, err := d.Decode(map[string]any{"a": "x", "b": chain(lazyLimit + 1)})
	stopIn(t, err)
	if fallbacks != 0 {
		t.Fatal(fallbacks)
	}
}

func TestARunStoppedInTheFirstAlternativeOfOneOfDoesNotRunTheSecond(t *testing.T) {
	var supplied, second int
	d := raoh.OneOf(tree(&supplied), raoh.NewDecoder(func(any) (int, error) {
		second++
		return 0, nil
	}))

	_, err := d.Decode(chain(lazyLimit + 1))
	stopIn(t, err)
	if second != 0 {
		t.Fatal(second)
	}
}

func TestTheDepthOneChildOrAlternativeReachesIsNotCarriedToTheNext(t *testing.T) {
	var supplied int
	t.Run("children", func(t *testing.T) {
		// Each child is the top of a chain as deep as the limit allows below the root.
		if v, err := tree(&supplied).Decode(node(chain(lazyLimit-1), chain(lazyLimit-1))); err != nil || v != lazyLimit+1 {
			t.Fatal(v, err)
		}
	})
	t.Run("alternatives", func(t *testing.T) {
		failsAsDeep := tree(&supplied).AndThen(func(int) (int, error) {
			return 0, raoh.Invalid(raoh.NewIssue("deep"))
		})
		if v, err := raoh.OneOf(failsAsDeep, tree(&supplied)).Decode(chain(lazyLimit)); err != nil || v != lazyLimit+1 {
			t.Fatal(v, err)
		}
	})
}

// Each combinator that looks at what a decoder inside it gave, rather than
// returning it as it is, neither takes a stop for issues nor runs anything
// after it. Where one gathers issues, an issue comes before the stop, and the
// stop is still what Decode returns.
func TestACombinatorNeitherGathersAStopNorRunsAnythingAfterIt(t *testing.T) {
	var supplied, called int
	count := func(int) int { called++; return 0 }
	countErr := func(int) (int, error) { called++; return 0, nil }
	var stopsString raoh.Decoder[any, string]
	stopsString = raoh.Lazy(func() raoh.Decoder[any, string] { return stopsString })
	// A Lazy of tree enters 129 Lazy decoders on stops and one on goesOn.
	stops, goesOn := chain(lazyLimit), chain(0)
	inner := lazyTree(&supplied)
	// The issue before the stop is the Lazy of tree given 1, which enters one.
	issuesBefore := map[string]int{"Object": 1, "List": 1, "Dict": 1}

	for _, c := range []struct {
		name string
		d    raoh.Decoder[any, int]
		in   any
	}{
		{"Object", raoh.Object(raoh.Fields().Field("a", inner).Field("b", inner).Field("c", inner)).Strict().
			Map(func(a, b, c int) int { called++; return 0 }), map[string]any{"a": 1, "b": stops, "c": goesOn, "d": 0}},
		{"Strict", raoh.Strict(inner).Map(count), stops},
		{"OneOf", raoh.OneOf[int](raoh.Int(), inner, raoh.NewDecoder(func(any) (int, error) { called++; return 0, nil })), stops},
		{"Optional", raoh.Object(raoh.Fields().Field("a", raoh.Optional(inner))).
			Map(func(*int) int { called++; return 0 }), map[string]any{"a": stops}},
		{"PresenceOf", raoh.Object(raoh.Fields().Field("a", raoh.PresenceOf(inner))).
			Map(func(raoh.Presence[int]) int { called++; return 0 }), map[string]any{"a": stops}},
		{"List", raoh.List(inner).Map(func([]int) int { called++; return 0 }), []any{1, stops, goesOn}},
		{"Dict", raoh.Dict(inner).Map(func(map[string]int) int { called++; return 0 }), map[string]any{"a": 1, "b": stops, "c": goesOn}},
		{"Nullable", raoh.Nullable(inner).Map(func(*int) int { called++; return 0 }), stops},
		{"Map", inner.Map(count), stops},
		{"AndThen", inner.AndThen(countErr), stops},
		{"AndThenWithPath", inner.AndThenWithPath(func(int, raoh.Path) (int, error) { called++; return 0, nil }), stops},
		{"Pipe", inner.Pipe(raoh.NewDecoder(countErr)), stops},
		{"Refine", inner.Refine(func(int) bool { called++; return false }, "c", "m"), stops},
		{"RefineWithMeta", inner.RefineWithMeta(func(int) bool { called++; return false }, "c", "m",
			func(int) map[string]any { called++; return nil }), stops},
		{"RefineWithPath", inner.RefineWithPath(func(int, raoh.Path) error { called++; return nil }), stops},
		{"DiscriminateBy", raoh.DiscriminateBy("kind", stopsString,
			map[string]raoh.DecoderOf[int]{"x": raoh.NewDecoder(func(any) (int, error) { called++; return 0, nil })}),
			map[string]any{"kind": "x"}},
		{"EnumOfWith", raoh.EnumOfWith(map[string]int{"x": 0}, stopsString).Map(count), "x"},
		{"LiteralWith", raoh.LiteralWith("x", stopsString).Map(func(string) int { called++; return 0 }), "x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			supplied, called = 0, 0
			_, err := c.d.Decode(c.in)
			stopIn(t, err)
			if called != 0 || supplied > lazyLimit+issuesBefore[c.name] {
				t.Fatal(called, supplied)
			}
		})
	}
}
