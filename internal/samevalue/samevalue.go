// Package samevalue gives values a key that two values share exactly when the
// value model of the Raoh Specification says they are the same value.
//
// Go's == differs from the value model in two places. It holds -0 and +0
// equal and a NaN unequal to every NaN, where the value model holds -0 and +0
// two values and every NaN one. It compares a time.Time by its *time.Location,
// where the value model compares an offset date-time by its date, time and
// offset, so two times written with the same offset are different under ==
// when each was read into a zone of its own: time.FixedZone("", offset)
// shares one location only for whole hours from -12 to +14, and time.UTC is
// not the location FixedZone gives for the offset 0. Every place that compares values,
// or keeps them in a map, goes through Key, so that no place compares them
// with == on its own. The one exception is ToSet, whose result is a Go map
// keyed by the values themselves, a divergence the conformance declaration
// names.
package samevalue

import (
	"math"
	"reflect"
	"time"
	"unsafe"
)

type float64Key uint64

type float32Key uint32

type complexKey struct{ re, im float64Key }

type timeKey struct {
	seconds int64
	nanos   int32
	offset  int
}

// Key returns the function that gives a value of T its key: a comparable
// value, usable as a map key, that two values of T share exactly when they are
// the same. T must hold no interface, as hashable.Type requires; the key of a
// pointer or channel is the address, as == compares them.
//
// A type is keyed by what it is made of, not by its name: a type defined from
// a float, a complex number or time.Time is keyed as that type is. A type that
// holds none of them anywhere outside a pointer is its own key.
func Key[T any]() func(T) any {
	t := reflect.TypeFor[T]()
	if !differs(t) {
		return func(v T) any { return v }
	}
	key := keyOf(t)
	return func(v T) any { return key(reflect.ValueOf(&v).Elem()) }
}

var timeType = reflect.TypeFor[time.Time]()

// isTime reports whether t is time.Time or a type defined from it, such as
// type Stamp time.Time: a struct converts to time.Time only when its
// underlying type is time.Time's, whose fields no other package can name.
func isTime(t reflect.Type) bool { return t.Kind() == reflect.Struct && t.ConvertibleTo(timeType) }

// differs reports whether == can differ from the value model on values of t.
func differs(t reflect.Type) bool {
	if isTime(t) {
		return true
	}
	switch t.Kind() {
	case reflect.Float32, reflect.Float64, reflect.Complex64, reflect.Complex128:
		return true
	case reflect.Array:
		return differs(t.Elem())
	case reflect.Struct:
		for i := range t.NumField() {
			if f := t.Field(i); f.Name != "_" && differs(f.Type) {
				return true
			}
		}
	}
	return false
}

// keyOf returns the key of an addressable value of t.
func keyOf(t reflect.Type) func(reflect.Value) any {
	if !differs(t) {
		// The value may be an unexported field, whose Interface panics; a
		// value at the same address is read through a type that is
		// exported.
		return func(v reflect.Value) any { return reflect.NewAt(t, unsafe.Pointer(v.UnsafeAddr())).Elem().Interface() }
	}
	if isTime(t) {
		// t has time.Time's underlying type, and so its layout.
		return func(v reflect.Value) any {
			at := *(*time.Time)(unsafe.Pointer(v.UnsafeAddr()))
			_, offset := at.Zone()
			return timeKey{at.Unix(), int32(at.Nanosecond()), offset}
		}
	}
	switch t.Kind() {
	case reflect.Float32:
		return func(v reflect.Value) any { return float32Key(float32Bits(float32(v.Float()))) }
	case reflect.Float64:
		return func(v reflect.Value) any { return float64Key(float64Bits(v.Float())) }
	case reflect.Complex64, reflect.Complex128:
		return func(v reflect.Value) any {
			c := v.Complex()
			return complexKey{float64Key(float64Bits(real(c))), float64Key(float64Bits(imag(c)))}
		}
	case reflect.Array:
		elem := keyOf(t.Elem())
		return composite(t.Len(), func(v reflect.Value, i int) any { return elem(v.Index(i)) })
	}
	// A struct: blank fields are left out, as == leaves them out.
	var fields []int
	var keys []func(reflect.Value) any
	for i := range t.NumField() {
		if f := t.Field(i); f.Name != "_" {
			fields = append(fields, i)
			keys = append(keys, keyOf(f.Type))
		}
	}
	return composite(len(fields), func(v reflect.Value, i int) any { return keys[i](v.Field(fields[i])) })
}

// composite returns the key of a value made of n parts, the key of each
// given by part: an array of the n keys, which == compares part by part.
func composite(n int, part func(v reflect.Value, i int) any) func(reflect.Value) any {
	array := reflect.ArrayOf(n, reflect.TypeFor[any]())
	return func(v reflect.Value) any {
		key := reflect.New(array).Elem()
		for i := range n {
			if k := part(v, i); k != nil {
				key.Index(i).Set(reflect.ValueOf(k))
			}
		}
		return key.Interface()
	}
}

// float64Bits gives every NaN the same bits, and -0 and +0 their own.
func float64Bits(f float64) uint64 {
	if f != f {
		return math.Float64bits(math.NaN())
	}
	return math.Float64bits(f)
}

func float32Bits(f float32) uint32 {
	if f != f {
		return math.Float32bits(float32(math.NaN()))
	}
	return math.Float32bits(f)
}
