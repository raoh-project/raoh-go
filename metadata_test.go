package raoh_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/raoh-project/raoh-go"
)

// shared is a list of depth levels, each holding the one below twice: depth
// slices, which a copy would make 2^depth.
// level is an integer that encoding/json writes as a key by its MarshalText.
type level int

func (l level) MarshalText() ([]byte, error) { return fmt.Appendf(nil, "level-%d", int(l)), nil }

func shared(depth int) any {
	var v any = "leaf"
	for range depth {
		v = []any{v, v}
	}
	return v
}

// What a caller gives an issue or a message is refused where it is no
// metadata: a map whose keys are neither strings nor integers, so that a
// message orders a map's entries by keys that are all unequal; one whose keys
// have a MarshalText, which encoding/json would call to write them; and a
// value whose copy would hold more than 100000 values, however few it holds
// itself.
func TestWhatIsNoMetadataIsRefusedWhereItIsGiven(t *testing.T) {
	for name, v := range map[string]any{
		"a map keyed by floats":       map[float64]string{math.NaN(): "x"},
		"a map keyed by booleans":     map[bool]string{true: "yes"},
		"a map keyed by a text level": map[level]int{1: 1},
		"a list sharing parts":        shared(30),
	} {
		if !panics(func() { raoh.NewIssue("custom").WithMeta("value", v) }) {
			t.Errorf("WithMeta, %s: taken", name)
		}
		if got := recovered(func() { raoh.Interpolate("{value}", map[string]any{"value": v}) }); !strings.HasPrefix(got, "raoh: the value of {value} ") {
			t.Errorf("Interpolate, %s: %q", name, got)
		}
	}
	raoh.NewIssue("custom").WithMeta("value", map[label]uint8{"a": 1})
}

// recovered is what f panics with, written, or "" where it does not panic.
func recovered(f func()) (got string) {
	defer func() {
		if r := recover(); r != nil {
			got = fmt.Sprint(r)
		}
	}()
	f()
	return ""
}

// nested is v held in depth slices, one inside the other.
func nested(depth int, v any) any {
	for range depth {
		v = []any{v}
	}
	return v
}

// What WithMeta takes, Meta and Render give back: depth is counted from the
// value under the key, wherever the issue copies it.
func TestWhatAnIssueTookItGivesBack(t *testing.T) {
	issue := raoh.NewIssue("custom").WithMeta("value", nested(1000, "leaf"))
	if got := issue.Meta()["value"]; got == nil {
		t.Fatal("Meta lost the value")
	}
	issues := raoh.Issues{}.Add(issue)
	if _, err := json.Marshal(issues.Render(raoh.English)); err != nil {
		t.Fatal(err)
	}
	if !panics(func() { raoh.NewIssue("custom").WithMeta("value", nested(1001, "leaf")) }) {
		t.Error("a value nested deeper than 1000 was taken")
	}
	refined := raoh.Int().RefineWithMeta(func(int) bool { return false }, "custom", "m",
		func(int) map[string]any { return map[string]any{"value": nested(1000, "leaf")} })
	if _, err := refined.Decode(1); err == nil {
		t.Fatal("no issue")
	} else if _, err := json.Marshal(issuesIn(t, err).Render(raoh.English)); err != nil {
		t.Fatal(err)
	}
}

// The issues of one decoder share what its configuration put in them, and a
// change to what Meta gives reaches none of them.
func TestWhatMetaGivesIsTheCallersOwn(t *testing.T) {
	d := raoh.String().OneOf("a", "b")
	first := issuesIn(t, second(d.Decode("x"))).All()[0]
	first.Meta()["allowed"].([]string)[0] = "changed"
	again := issuesIn(t, second(d.Decode("x"))).All()[0]
	if got := again.Meta()["allowed"].([]string)[0]; got != "a" {
		t.Errorf("allowed is %q", got)
	}
}

func second[A, B any](_ A, b B) B { return b }

// What a decoder found in the input is named in words where an issue cannot
// hold it, and the issue is made all the same. The words name the bounds the
// duplicate was read with, one level down in the list and with the values the
// list leaves it: a list as deep as a value under a key may be is one level
// too deep in the list, and is no deeper than 1000.
func TestADuplicateNoIssueCanHoldIsNamed(t *testing.T) {
	self := map[string]any{}
	self["self"] = self
	deep := nested(1000, "leaf")
	accept := raoh.NewDecoder(func(v any) (any, error) { return v, nil })
	for name, c := range map[string]struct {
		input any
		says  string
	}{
		"a map that holds itself":   {self, "value nested deeper than 999"},
		"a list as deep as allowed": {deep, "value nested deeper than 999"},
		"a list sharing its parts":  {shared(30), "value holding more than 99999 values"},
		"a map keyed by a level":    {map[level]int{1: 1}, "map whose keys have exported methods"},
		"a map keyed by floats":     {map[float64]int{math.NaN(): 1}, "map whose keys are no strings or integers"},
	} {
		_, err := raoh.List(accept).UniqueBy(func(any) int { return 0 }).Decode([]any{c.input, c.input})
		issue := issuesIn(t, err).All()[0]
		if issue.Code() != raoh.CodeDuplicateElement {
			t.Fatalf("%s: %v", name, issue)
		}
		if got := issue.Meta()["duplicates"]; !equalJSON(got, []any{c.says}) {
			t.Errorf("%s: duplicates %v", name, got)
		}
	}
}

// A map shaped as an object, whose key is no text, is refused where its
// members are read: neither Strict nor an object of optional fields reads it as
// having none.
func TestAMapWhoseKeyIsNoTextIsRefusedWhereItsMembersAreRead(t *testing.T) {
	accept := raoh.NewDecoder(func(v any) (any, error) { return v, nil })
	optional := raoh.Object(raoh.Fields().Field("id", raoh.Optional(raoh.Int()))).Map(func(*int) int { return 0 })
	for name, d := range map[string]raoh.Decoder[any, any]{
		"Strict":             raoh.Strict(accept, "id"),
		"an optional object": optional.Map(func(int) any { return nil }),
		"an object's Strict": raoh.Object(raoh.Fields().Field("id", raoh.Optional(raoh.Int()))).Strict().Map(func(*int) any { return nil }),
	} {
		_, err := d.Decode(map[string]any{"id": 1, "extra": 2, notText: 3})
		issue := issuesIn(t, err).All()[0]
		if issue.Code() != raoh.CodeTypeMismatch || issue.Meta()["actual"] != "map with a non-UTF-8 key" {
			t.Errorf("%s: %v %v", name, issue, issue.Meta())
		}
	}
	if _, err := raoh.Strict(accept, "id").Decode(map[string]any{"id": 1, "extra": 2}); err == nil {
		t.Error("Strict passed an unknown member")
	}
}

func issuesIn(t *testing.T, err error) *raoh.Issues {
	t.Helper()
	issues, ok := errors.AsType[*raoh.Issues](err)
	if !ok {
		t.Fatalf("want *raoh.Issues, got %v", err)
	}
	return issues
}

func equalJSON(a, b any) bool {
	x, errA := json.Marshal(a)
	y, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(x) == string(y)
}
