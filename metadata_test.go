package raoh_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/raoh-project/raoh-go"
)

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
// hold it, and the issue is made all the same.
func TestADuplicateNoIssueCanHoldIsNamed(t *testing.T) {
	self := map[string]any{}
	self["self"] = self
	deep := nested(1000, "leaf")
	accept := raoh.NewDecoder(func(v any) (any, error) { return v, nil })
	for name, c := range map[string]struct {
		input any
		says  string
	}{
		"a map that holds itself":   {self, "value that holds itself"},
		"a list as deep as allowed": {deep, "value nested deeper than 1000"},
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
