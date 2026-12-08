package raoh

import (
	"fmt"
	"reflect"
	"strconv"
)

// What an issue's metadata holds, decided in one place.
//
// Metadata is a tree of values like JSON's: scalars, and slices, arrays, maps
// and interfaces holding more of them, a map's keys being strings or integers
// of a type with no exported methods: keys that read as text with no
// conversion of the program's, as a member name of JSON is text, and that
// order by their values, each unequal to every other. A key of another kind,
// or of a type with exported methods, such as a MarshalText that encoding/json
// calls to write an integer key, could be read as text only by running the
// program's code. The rule asks for no methods rather than for none of the
// ones an encoder is known to call, so that it holds whatever encoder writes
// the issue, and refuses a harmless method as well. An issue
// holds a copy of its own of every slice, array, map and
// interface in it, at any depth, and refuses a tree that holds a string or a
// map key that is not UTF-8, a map whose keys are of another kind, that nests
// deeper than metaDepth, a value that holds itself included, or that holds
// more than metaValues values in all, counted as the copy would make them, so
// that a value sharing one slice in many places counts each place. A struct or
// a pointer in the tree, such as a time.Time, is a value of the caller's: it is
// held as it was given, and nothing in it is read, so Raoh says nothing of what
// it holds, the text in it included, and encoding/json writes it as its type
// says, a MarshalJSON of the program's included.
//
// metaCopy is that one reading, and every use of metadata asks it:
//
//   - what a caller gives an issue, with WithMeta or RefineWithMeta, is refused
//     with a panic where metaCopy refuses it;
//   - what a decoder's configuration puts in its issues, such as the element
//     Contains requires, is refused the same way when the decoder is built;
//   - a value a decoder found in the input, which no one chose, is named in
//     words where metaCopy refuses it, and the issue is made all the same;
//   - Meta and Render copy what an issue holds with it again, which it cannot
//     refuse, since its depth and its values are counted the same way from the
//     value under each key.
//
// So what reads an issue's metadata, such as a message, reads a finite tree
// whose maps have keys that order as numbers or as text, and need not ask.

// metaDepth is how deep a value under one key of an issue's metadata may nest:
// how many non-empty slices and maps may hold one another within it.
const metaDepth = 1000

// metaValues is how many values a value under one key of an issue's metadata
// may hold in all: the elements of its slices and arrays and the entries of
// its maps. A message writes at most messageFormValues of them; what
// holds a hundred times as many is data, not what an issue says.
const metaValues = 100_000

// metaRefusal is why metaCopy refuses a value, and the words a value a decoder
// found is named with in its place.
type metaRefusal struct {
	reason string
	name   string
}

// nonUTF8String is what names a value holding a string that is not UTF-8, as
// ActualOf names such an input.
const nonUTF8String = "non-UTF-8 string"

// metaReading is where one metaCopy is within the value it reads: how many
// non-empty slices and maps it is inside of, and the bounds of that copy,
// which every part of it shares. A reading belongs to one call of
// tryMetaCopy, which makes it and drops it whether the copy is made or
// refused: what a refused copy had spent is never read again, so whether a
// value is held depends neither on another value nor on the order a map gave
// its entries in. Which words name a value refused for more than one reason
// may depend on that order.
type metaReading struct {
	depth  int
	bounds *metaBounds
}

// metaBounds is what one copy may take, and what is left of it. A refusal
// names these numbers, the bounds this copy was given, so its words are true
// of the value they name whatever bounds its caller chose.
type metaBounds struct {
	deepest int
	values  int
	left    int
}

// held is a value as an issue holds it under a key: a copy metaCopy made, which
// nothing changes, so that issues may share it. A decoder's configuration is
// held once, when the decoder is built, and each issue it makes holds that.
type held struct{ value any }

// metaValue is v as an issue holds it under a key. It panics, naming what keeps
// v from being metadata, where metaCopy refuses it.
func metaValue(v any) held {
	return metaValueAs(v, "metadata")
}

// metaValueAs is metaValue with what naming v in the panic, as a decoder's
// configuration is refused when the decoder is built.
func metaValueAs(v any, what string) held {
	copied, refusal := tryMetaCopy(v, underAKey)
	if refusal != nil {
		panic("raoh: " + what + " " + refusal.reason)
	}
	return held{copied}
}

// heldAll is items, values a decoder found, as an issue holds the list of them
// under a key: always a list, which metaCopy takes. It is the copy of items
// where metaCopy takes that. Otherwise each element is read on its own, one
// level down, with an equal share of what the list leaves after its own
// entries, and is its copy where that takes it and the words for why where it
// does not: so whether an element is held depends on it alone, and the shares
// bound both what the list holds and what reading it costs. A list longer than
// metaValues keeps the first metaValues-1 and says how many more there were in
// the last.
func heldAll[T any](items []T) held {
	if copied, refusal := tryMetaCopy(items, underAKey); refusal == nil {
		return held{copied}
	}
	shown, more := items, 0
	if len(items) > metaValues {
		shown, more = items[:metaValues-1], len(items)-(metaValues-1)
	}
	out := make([]any, 0, len(shown)+min(more, 1))
	share := (metaValues - cap(out)) / len(shown)
	for _, item := range shown {
		copied, refusal := tryMetaCopy(item, metaBounds{deepest: metaDepth - 1, values: share})
		if refusal != nil {
			copied = refusal.name
		}
		out = append(out, copied)
	}
	if more > 0 {
		out = append(out, "and "+strconv.Itoa(more)+" more")
	}
	return held{out}
}

// underAKey is what a value under one key of an issue's metadata may take.
var underAKey = metaBounds{deepest: metaDepth, values: metaValues}

// tryMetaCopy is metaCopy of v within b, or why it refuses v. The reading it
// makes is its own, and starts with all of b.values left.
func tryMetaCopy(v any, b metaBounds) (copied any, refusal *metaRefusal) {
	defer func() {
		if x := recover(); x != nil {
			m, ok := x.(metaRefusal)
			if !ok {
				panic(x)
			}
			refusal = &m
		}
	}()
	b.left = b.values
	return metaCopy(v, metaReading{0, &b}), nil
}

// metaCopy is v with every slice, array, map and interface of its tree copied,
// so that what an issue holds is its own and what it hands out is the
// caller's. A nil slice or map stays nil, whichever way it is copied: a test
// holds the copy without reflect to what deepCopy gives. It panics with a
// metaRefusal where v is no metadata, before the stack, which no recover
// reaches, runs out on a value that holds itself or nests without end, and
// before it makes a slice or map that would take it past metaValues.
func metaCopy(v any, r metaReading) any {
	switch x := v.(type) {
	case string:
		// v as it was given, so that the string is not boxed again.
		metaText(x)
		return v
	case nil, bool, int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64,
		float32, float64, Decimal, temporalValue:
		// Nothing in these can be changed through the issue.
		return v
	case map[string]any:
		// The two kinds of container metadata most often holds, copied without
		// reflect. Each answers as deepCopy does, nil kept nil.
		if x == nil {
			return x
		}
		inner := r.entered(reflect.ValueOf(x))
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[metaText(k)] = metaCopy(e, inner)
		}
		return out
	case []any:
		if x == nil {
			return x
		}
		inner := r.entered(reflect.ValueOf(x))
		out := make([]any, len(x))
		for n, e := range x {
			out[n] = metaCopy(e, inner)
		}
		return out
	}
	return deepCopy(reflect.ValueOf(v), r).Interface()
}

func deepCopy(v reflect.Value, r metaReading) reflect.Value {
	switch v.Kind() {
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		inner := r.entered(v)
		out := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			out.Index(i).Set(deepCopy(v.Index(i), inner))
		}
		return out
	case reflect.Array:
		r.spend(v.Len())
		out := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			out.Index(i).Set(deepCopy(v.Index(i), r))
		}
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		metaKeys(v.Type().Key())
		inner := r.entered(v)
		out := reflect.MakeMapWithSize(v.Type(), v.Len())
		for it := v.MapRange(); it.Next(); {
			out.SetMapIndex(deepCopy(it.Key(), inner), deepCopy(it.Value(), inner))
		}
		return out
	case reflect.String:
		metaText(v.String())
		return v
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		out := reflect.New(v.Type()).Elem()
		out.Set(deepCopy(v.Elem(), r))
		return out
	default:
		return v
	}
}

// metaText is s, which metadata holds, refused where it is not UTF-8.
func metaText(s string) string {
	if !isText(s) {
		panic(metaRefusal{fmt.Sprintf("holds a string that is not UTF-8: %q", s), nonUTF8String})
	}
	return s
}

// metaKeys refuses a map whose keys are neither strings nor integers.
func metaKeys(key reflect.Type) {
	if key.NumMethod() > 0 || reflect.PointerTo(key).NumMethod() > 0 {
		panic(metaRefusal{"holds a map whose keys are " + key.String() +
			", a type with exported methods, which an encoder may call to write a key",
			"map whose keys have exported methods"})
	}
	switch key.Kind() {
	case reflect.String, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return
	}
	panic(metaRefusal{"holds a map whose keys are " + key.String() + ", where a key is a string or an integer",
		"map whose keys are no strings or integers"})
}

// entered is r inside the non-empty slice or map v as well, with its values
// spent. It refuses v where that is deeper than its bounds allow: a value that holds
// itself nests without end, so it is refused here too. An empty slice or map
// holds nothing to be inside.
func (r metaReading) entered(v reflect.Value) metaReading {
	if v.Len() == 0 {
		return r
	}
	if deepest := r.bounds.deepest; r.depth >= deepest {
		panic(metaRefusal{"nests deeper than " + strconv.Itoa(deepest) + ", or holds itself",
			"value nested deeper than " + strconv.Itoa(deepest)})
	}
	r.spend(v.Len())
	return metaReading{r.depth + 1, r.bounds}
}

// spend takes n values from what is left to r, and refuses the value where
// fewer than n are left. It asks before it takes, so what is left is never
// less than none, and no n, however large, can wrap it round.
func (r metaReading) spend(n int) {
	b := r.bounds
	if n > b.left {
		panic(metaRefusal{"holds more than " + strconv.Itoa(b.values) + " values",
			"value holding more than " + strconv.Itoa(b.values) + " values"})
	}
	b.left -= n
}
