package raoh

import "testing"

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
