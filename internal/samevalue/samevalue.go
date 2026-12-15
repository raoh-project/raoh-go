// Package samevalue gives values a key that two values share exactly when the
// value model of the Raoh Specification says they are the same value, for the
// values whose sameness Go's == gets wrong: floats and offset date-times.
//
// Go's == holds -0 and +0 equal and a NaN unequal to every NaN, where the
// value model holds -0 and +0 two values and every NaN one. It compares a
// time.Time by its *time.Location, where the value model compares an offset
// date-time by its date, time and offset, so two times written with the same
// offset are different under == when each was read into a zone of its own:
// time.FixedZone("", offset) shares one location only for whole hours from
// -12 to +14, and time.UTC is not the location FixedZone gives for the offset
// 0.
//
// Every other type, a struct, array or complex number among them, keeps Go's
// ==, even when it holds a float or a time: such a value is one the user
// defines the meaning of, such as the result of Map, not a value of the value
// model. ToSet keeps == too, as its result is a Go map keyed by the values
// themselves, a divergence the conformance declaration names.
package samevalue

import (
	"math"
	"reflect"
	"time"
)

type timeKey struct {
	seconds int64
	nanos   int32
	offset  int
}

var timeType = reflect.TypeFor[time.Time]()

// Key returns the function that gives a value of T its key: a comparable
// value, usable as a map key, that two values of T share exactly when they
// are the same.
//
// A float32 or float64, or a type defined from one, is keyed by its bits,
// with every NaN given the same bits. time.Time, or a type defined from it,
// is keyed by its instant and offset. Any other value is its own key, so it
// is compared with ==.
func Key[T any]() func(T) any {
	t := reflect.TypeFor[T]()
	switch {
	case t.Kind() == reflect.Float32 || t.Kind() == reflect.Float64:
		// A float32 widens to a float64 with its sign and its NaN kept.
		return func(v T) any {
			f := reflect.ValueOf(v).Float()
			if f != f {
				return math.Float64bits(math.NaN())
			}
			return math.Float64bits(f)
		}
	case t.Kind() == reflect.Struct && t.ConvertibleTo(timeType):
		// A struct converts to time.Time only when its underlying type is
		// time.Time's, whose fields no other package can name.
		return func(v T) any {
			at := reflect.ValueOf(v).Convert(timeType).Interface().(time.Time)
			_, offset := at.Zone()
			return timeKey{at.Unix(), int32(at.Nanosecond()), offset}
		}
	}
	return func(v T) any { return v }
}
