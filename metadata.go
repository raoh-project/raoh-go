package raoh

import (
	"fmt"
	"reflect"
	"slices"
	"strconv"
)

// What an issue's metadata holds, decided in one place.
//
// Metadata is a tree of values like JSON's: scalars, and slices, arrays, maps
// and interfaces holding more of them. An issue holds a copy of its own of every
// slice, array, map and interface in it, at any depth, and refuses a tree that
// holds a string or a map key that is not UTF-8, that holds itself, or that nests
// deeper than metaDepth. A struct or a pointer in the tree, such as a
// time.Time, is a value of the caller's: it is held as it was given, and
// nothing in it is read, so Raoh says nothing of what it holds, the text in it
// included, and encoding/json writes it as its type says, a MarshalJSON of the
// program's included.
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
//     refuse, since depth is counted the same way from the value under each key.

// metaDepth is how deep a value under one key of an issue's metadata may nest:
// how many non-empty slices and maps may hold one another within it.
const metaDepth = 1000

// metaRefusal is why metaCopy refuses a value, and the words a value a decoder
// found is named with in its place.
type metaRefusal struct {
	reason string
	name   string
}

// nonUTF8String is what names a value holding a string that is not UTF-8, as
// ActualOf names such an input.
const nonUTF8String = "non-UTF-8 string"

// metaReading is where metaCopy is within the value under one key: the
// non-empty slices and maps it is inside of, and how many levels held that
// value before them.
type metaReading struct {
	holders []holder
	above   int
}

// holder is a slice or a map that values are held in: where it starts, and
// how many it holds, since a shorter slice of the same array is another.
type holder struct {
	at  uintptr
	len int
}

// metaValue is v as an issue holds it under a key. It panics, naming what keeps
// v from being metadata, where metaCopy refuses it.
func metaValue(v any) any {
	return metaValueAs(v, "metadata")
}

// metaValueAs is metaValue with what naming v in the panic, as a decoder's
// configuration is refused when the decoder is built.
func metaValueAs(v any, what string) any {
	defer func() {
		if r := recover(); r != nil {
			refusal, ok := r.(metaRefusal)
			if !ok {
				panic(r)
			}
			panic("raoh: " + what + " " + refusal.reason)
		}
	}()
	return metaCopy(v, metaReading{})
}

// described is v, a value a decoder found, as metadata holds it within a value
// above levels deep under its key, and whether that is v: v itself where
// metaCopy takes it, and otherwise the words for why it does not.
func described(v any, above int) (held any, whole bool) {
	defer func() {
		if r := recover(); r != nil {
			refusal, ok := r.(metaRefusal)
			if !ok {
				panic(r)
			}
			held, whole = refusal.name, false
		}
	}()
	metaCopy(v, metaReading{above: above})
	return v, true
}

// describedAll is items, values a decoder found, as metadata holds the list of
// them: items itself where metaCopy takes every one, and otherwise the list of
// what described makes of each.
func describedAll[T any](items []T) any {
	out := make([]any, len(items))
	all := true
	for n, item := range items {
		var whole bool
		out[n], whole = described(item, 1)
		all = all && whole
	}
	if all {
		return items
	}
	return out
}

// metaCopy is v with every slice, array, map and interface of its tree copied,
// so that what an issue holds is its own and what it hands out is the
// caller's. A nil slice or map stays nil, whichever way it is copied: a test
// holds the copy without reflect to what deepCopy gives. It panics with a
// metaRefusal where v is no metadata, before the stack, which no recover
// reaches, runs out on a value that holds itself or nests without end.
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
		out := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			out.Index(i).Set(deepCopy(v.Index(i), r))
		}
		return out
	case reflect.Map:
		if v.IsNil() {
			return v
		}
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

// entered is r inside the slice or map v as well. It refuses v where r is
// inside v already, or as deep as metaDepth. An empty slice holds nothing to be
// inside, and shares its address with other empty slices, so it is not one.
func (r metaReading) entered(v reflect.Value) metaReading {
	if v.Len() == 0 {
		return r
	}
	at := holder{v.Pointer(), v.Len()}
	if slices.Contains(r.holders, at) {
		panic(metaRefusal{"holds itself, and no copy of it is finite", "value that holds itself"})
	}
	if r.above+len(r.holders) >= metaDepth {
		panic(metaRefusal{"nests deeper than " + strconv.Itoa(metaDepth), "value nested deeper than " + strconv.Itoa(metaDepth)})
	}
	return metaReading{append(r.holders[:len(r.holders):len(r.holders)], at), r.above}
}
