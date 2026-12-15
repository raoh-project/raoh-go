package samevalue

import (
	"math"
	"testing"
	"time"
)

var (
	negZero  = math.Copysign(0, -1)
	otherNaN = math.Float64frombits(0xfffc000000000000) // not the bits of math.NaN()
)

func same[T any](a, b T) bool {
	key := Key[T]()
	return key(a) == key(b)
}

type (
	celsius float64
	ratio   float32
	stamp   time.Time
)

// A float, or a type defined from one, is compared as the value model does:
// -0 and +0 are two values, and every NaN is one.
func TestKeyComparesFloatsAsTheValueModelDoes(t *testing.T) {
	if same(0, negZero) || !same(math.NaN(), otherNaN) || !same(1.5, 1.5) {
		t.Error("float64")
	}
	if same(float32(0), float32(negZero)) || !same(float32(math.NaN()), float32(otherNaN)) {
		t.Error("float32")
	}
	if same(celsius(0), celsius(negZero)) || !same(celsius(math.NaN()), celsius(otherNaN)) {
		t.Error("a type defined from float64")
	}
	if same(ratio(0), ratio(negZero)) || !same(ratio(math.NaN()), ratio(otherNaN)) {
		t.Error("a type defined from float32")
	}
}

// A time.Time, or a type defined from it, is the same as another with the
// same date, time and offset, whatever *time.Location holds the offset.
func TestKeyComparesTimesAsTheValueModelDoes(t *testing.T) {
	at := func(zone *time.Location) time.Time { return time.Date(2020, 1, 1, 0, 0, 0, 0, zone) }
	a, b := at(time.FixedZone("", 5400)), at(time.FixedZone("", 5400))
	if !same(a, b) || !same(at(time.UTC), at(time.FixedZone("", 0))) || same(a, a.UTC()) {
		t.Error("time.Time")
	}
	if !same(stamp(a), stamp(b)) || same(stamp(a), stamp(a.UTC())) {
		t.Error("a type defined from time.Time")
	}
}

// Any other type keeps Go's ==, even when it holds a float or a time.
func TestKeyKeepsGoEqualityForEveryOtherType(t *testing.T) {
	type held struct {
		f  float64
		at time.Time
	}
	at := time.Date(2020, 1, 1, 0, 0, 0, 0, time.FixedZone("", 5400))
	pairs := [][2]held{
		{{f: 0}, {f: negZero}},
		{{f: math.NaN()}, {f: math.NaN()}},
		{{at: at}, {at: at}},
		{{at: at}, {at: at.In(time.FixedZone("", 5400))}},
	}
	for _, p := range pairs {
		if got := same(p[0], p[1]); got != (p[0] == p[1]) {
			t.Errorf("a struct %v: same is %v", p, got)
		}
	}
	if !same([1]float64{0}, [1]float64{negZero}) || same([1]float64{math.NaN()}, [1]float64{math.NaN()}) {
		t.Error("an array keeps ==")
	}
	if !same(complex(0, 0), complex(negZero, 0)) || same(complex(math.NaN(), 0), complex(math.NaN(), 0)) {
		t.Error("a complex number keeps ==")
	}
}
