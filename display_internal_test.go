package raoh

import (
	"strings"
	"testing"
	"time"
)

type color string

func (color) String() string { panic("the program's String ran") }

type point struct{ X, Y int }

func (point) String() string { panic("the program's String ran") }

// A message writes a value by what it holds, and calls no method of a type of
// the program's: a named string is its text, a struct or a pointer its type's
// name. This package's values and a time.Time are written as their types
// write them.
func TestAMessageWritesAValueByWhatItHoldsAndCallsNoMethodOfTheProgram(t *testing.T) {
	when := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		value any
		want  string
	}{
		{color("red"), "red"},
		{[]color{"red", "blue"}, "[red, blue]"},
		{point{1, 2}, "<raoh.point>"},
		{&point{1, 2}, "<*raoh.point>"},
		{map[color]point{"red": {}}, "{red=<raoh.point>}"},
		{func() {}, "<func()>"},
		{MustDecimal("1.50"), "1.50"},
		{when, when.String()},
	} {
		if got := display(c.value); got != c.want {
			t.Errorf("display(%#v) = %q, want %q", c.value, got, c.want)
		}
	}
}

// A slice or map held in itself is <cycle> in a message, and has no copy an
// issue can hold. A shorter slice of the same array is another value.
func TestAValueHeldInItselfIsWrittenAsACycleAndRefusedAsMetadata(t *testing.T) {
	m := map[string]any{}
	m["self"] = m
	s := []any{nil}
	s[0] = s
	if got := display(m); got != "{self=<cycle>}" {
		t.Errorf("display(m) = %q", got)
	}
	if got := display(s); got != "[<cycle>]" {
		t.Errorf("display(s) = %q", got)
	}
	for _, v := range []any{m, s, []any{m}} {
		func() {
			defer func() {
				if r := recover(); r == nil || !strings.Contains(r.(string), "holds itself") {
					t.Errorf("WithMeta(%T) recovered %v", v, r)
				}
			}()
			NewIssue("custom").WithMeta("value", v)
		}()
	}

	view := []any{"x", nil}
	view[1] = view[:1]
	if got := display(NewIssue("custom").WithMeta("value", view).Meta()["value"]); got != "[x, [x]]" {
		t.Errorf("the copy of a slice holding a shorter slice of itself is written %q", got)
	}
}

// A message goes 16 deep into values held in values, and writes at most 1000
// values; past either, what is left is "…".
func TestAMessageSaysWhereItStopped(t *testing.T) {
	var deep any = 0
	for range 20 {
		deep = []any{deep}
	}
	if got, want := display(deep), strings.Repeat("[", 16)+"…"+strings.Repeat("]", 16); got != want {
		t.Errorf("display(deep) = %q, want %q", got, want)
	}
	many := make([]int, 2000)
	for i := range many {
		many[i] = i
	}
	if got := display(many); !strings.HasSuffix(got, ", 998, …]") {
		t.Errorf("display(many) ends %q", got[len(got)-20:])
	}
}
