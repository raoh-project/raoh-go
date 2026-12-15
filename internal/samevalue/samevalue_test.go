package samevalue

import (
	"math"
	"testing"
	"time"
)

var (
	negZero  = math.Copysign(0, -1)
	otherNaN = math.Float64frombits(0x7ff8000000000001)
)

func same[T any](a, b T) bool {
	key := Key[T]()
	return key(a) == key(b)
}

// Each part that == compares otherwise is compared as the value model does
// wherever it sits: alone, in an array, and in an unexported field next to a
// field == compares as it is.
func TestKeyComparesEachPartAsTheValueModelDoes(t *testing.T) {
	type inner struct {
		name string
		at   time.Time
	}
	type outer struct {
		n    [1]float32
		c    complex128
		in   inner
		next *int
	}
	plusOne := func(minute int) time.Time { return time.Date(2020, 1, 1, 0, minute, 0, 0, time.FixedZone("", 5400)) }
	one, other := new(int), new(int)
	base := outer{n: [1]float32{float32(math.NaN())}, c: complex(0, math.NaN()), in: inner{"a", plusOne(0)}, next: one}
	cases := []struct {
		name string
		with func(o *outer)
		same bool
	}{
		{"a NaN of other bits", func(o *outer) { o.n[0] = float32(otherNaN); o.c = complex(0, otherNaN) }, true},
		{"the same offset in another zone", func(o *outer) { o.in.at = plusOne(0) }, true},
		{"-0", func(o *outer) { o.c = complex(negZero, math.NaN()) }, false},
		{"the same instant at another offset", func(o *outer) { o.in.at = plusOne(0).UTC() }, false},
		{"another time", func(o *outer) { o.in.at = plusOne(1) }, false},
		{"another field beside", func(o *outer) { o.in.name = "b" }, false},
		{"another pointer", func(o *outer) { o.next = other }, false},
	}
	for _, c := range cases {
		o := base
		c.with(&o)
		if got := same(base, o); got != c.same {
			t.Errorf("%s: same is %v", c.name, got)
		}
	}
	if !same(math.NaN(), otherNaN) || same(0, negZero) || same(float32(0), float32(negZero)) {
		t.Error("a float alone")
	}
}

type (
	stamp   time.Time
	celsius float64
	ratio   float32
	wave    complex64
)

// A named type is keyed by what it is made of, not by its name: one over
// time.Time as a time, alone, in an array and in a struct, and one over a
// float or complex number as that number.
func TestKeyComparesANamedTypeAsTheTypeItIsMadeOf(t *testing.T) {
	type held struct {
		at [1]stamp
	}
	at := func(zone *time.Location) time.Time { return time.Date(2020, 1, 1, 0, 0, 0, 0, zone) }
	a, b := at(time.FixedZone("", 5400)), at(time.FixedZone("", 5400))
	if !same(stamp(a), stamp(b)) || !same(held{[1]stamp{stamp(a)}}, held{[1]stamp{stamp(b)}}) {
		t.Error("the same offset in another zone")
	}
	if same(stamp(a), stamp(a.UTC())) {
		t.Error("the same instant at another offset")
	}
	if !same(celsius(math.NaN()), celsius(otherNaN)) || same(celsius(0), celsius(negZero)) ||
		!same(ratio(math.NaN()), ratio(otherNaN)) || same(ratio(0), ratio(negZero)) ||
		!same(wave(complex(0, math.NaN())), wave(complex(0, otherNaN))) {
		t.Error("a named number")
	}
}
