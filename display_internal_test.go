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
		{map[string]point{"red": {}}, "{red=<raoh.point>}"},
		{map[uintptr]string{7: "x"}, "{7=x}"},
		{func() {}, "<func()>"},
		{MustDecimal("1.50"), "1.50"},
		{when, when.String()},
	} {
		if got := display(metaValue(c.value)); got != c.want {
			t.Errorf("display(%#v) = %q, want %q", c.value, got, c.want)
		}
	}
}

// A slice or map held in itself has no copy an issue can hold, so no message
// meets one. A shorter slice of the same array is another value.
func TestAValueHeldInItselfIsRefusedAsMetadata(t *testing.T) {
	m := map[string]any{}
	m["self"] = m
	s := []any{nil}
	s[0] = s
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

	// One slice held twice, beside itself and in a sibling, is held in nothing
	// it holds.
	x := []any{"a"}
	NewIssue("custom").WithMeta("value", []any{[]any{x, x}, []any{x}})

	view := []any{"x", nil}
	view[1] = view[:1]
	if got := display(metaValue(NewIssue("custom").WithMeta("value", view).Meta()["value"])); got != "[x, [x]]" {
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
	if got, want := display(metaValue(deep)), strings.Repeat("[", 16)+"…"+strings.Repeat("]", 16); got != want {
		t.Errorf("display(deep) = %q, want %q", got, want)
	}
	many := make([]int, 2000)
	for i := range many {
		many[i] = i
	}
	if got := display(metaValue(many)); !strings.HasSuffix(got, ", 998, …]") {
		t.Errorf("display(many) ends %q", got[len(got)-20:])
	}

	// A map with more entries than are left to write is not read; one with
	// fewer is written in the order of its keys, as far as is left.
	wide := make(map[int]int, 2000)
	for i := range 2000 {
		wide[i] = i
	}
	heldWide := metaValue(wide)
	if got := display(heldWide); got != "{…}" {
		t.Errorf("display(wide) = %.40q", got)
	}
	// Writing each key would allocate a string apiece.
	if n := testing.AllocsPerRun(10, func() { display(heldWide) }); n > 10 {
		t.Errorf("display(wide) allocates %v times", n)
	}
	half := make(map[int]int, 600)
	for i := range 600 {
		half[i] = i
	}
	// The map, then 499 keys and their values: 999, and one left for no entry.
	if got := display(metaValue(half)); !strings.HasPrefix(got, "{0=0, 1=1, 2=2") || !strings.HasSuffix(got, "497=497, 498=498, …}") {
		t.Errorf("display(half) = %.40q … %q", got, got[len(got)-30:])
	}
}

// An entry of a map with one value left is not begun: its key and its value
// would be two.
func TestAMessageWritesNoMoreThanIsLeft(t *testing.T) {
	f := messageForm{left: 4}
	if got := f.write(map[string]int{"a": 1, "b": 2}); got != "{a=1, …}" || f.left < 0 {
		t.Errorf("%q, %d left", got, f.left)
	}
}
