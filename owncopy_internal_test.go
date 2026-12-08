package raoh

import (
	"math"
	"reflect"
	"testing"
	"time"
)

// ownCopy is equal to what it copies, nil kept nil and empty kept empty, at every depth and
// whichever path it takes, and shares no slice, array or map with it.
func TestAnOwnCopyIsEqualAndSharesNothing(t *testing.T) {
	when := time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)
	for _, v := range []any{
		nil, "s", 1, int32(2), 1.5, float32(0.5), true, MustDecimal("1.50"), when,
		[]any(nil), []any{}, map[string]any(nil), map[string]any{},
		[]string(nil), []string{}, []string{"a"}, map[string][]string{"a": nil, "b": {}},
		[]any{nil, []any(nil), map[string]any(nil), []int(nil), []any{}, "x"},
		map[string]any{"a": []any(nil), "b": map[string]any(nil), "c": []any{map[string]any{}}},
		[2][]int{nil, {1}}, [][2]any{{[]any(nil), map[string]any{}}},
	} {
		got := metaValue(v).value
		if !reflect.DeepEqual(got, v) {
			t.Errorf("metaValue(%#v) is %#v", v, got)
		}
		var slow any
		if v != nil {
			left := metaValues
			slow = deepCopy(reflect.ValueOf(v), metaReading{0, &left}).Interface()
		}
		if !reflect.DeepEqual(got, slow) {
			t.Errorf("metaValue(%#v) is %#v, and the copy through reflect %#v", v, got, slow)
		}
		if p, ok := shared(reflect.ValueOf(got), reflect.ValueOf(v)); ok {
			t.Errorf("metaValue(%#v) shares %s", v, p)
		}
	}
}

// The duplicates a decoder found are held as a list that metaCopy takes, so
// Meta never refuses them, however many there are: past metaValues, the last
// says how many more there were.
func TestDuplicatesAreHeldAsAListMetaTakes(t *testing.T) {
	h := heldAll(make([]int, metaValues+1))
	list, ok := h.value.([]any)
	if !ok || len(list) != metaValues || list[len(list)-1] != "and 2 more" {
		t.Fatalf("%T of %d, ending %v", h.value, len(list), list[len(list)-1])
	}
	if _, refusal := tryMetaCopy(h.value, 0, metaValues); refusal != nil {
		t.Error(refusal.reason)
	}
}

// A spend past what is left is refused and takes nothing, however large: two
// of the largest int would wrap a budget that took first round to where it
// began.
func TestASpendPastWhatIsLeftTakesNothing(t *testing.T) {
	left := metaValues
	r := metaReading{0, &left}
	for range 2 {
		func() {
			defer func() { _ = recover() }()
			r.spend(math.MaxInt)
		}()
		if left != metaValues {
			t.Fatalf("%d left", left)
		}
	}
}

// Whether a duplicate is held depends on it alone: an element refused before
// it takes nothing from it, whichever of its entries it read before it was
// refused. Run again, the map gives its entries in another order.
func TestADuplicateIsHeldOrNamedByItselfAlone(t *testing.T) {
	refused := map[string]any{"big": make([]int, 60_000), "\xff": nil}
	items := []any{refused, make([]int, 40_000)}
	for range 20 {
		if list := heldAll(items).value.([]any); reflect.TypeOf(list[1]) != reflect.TypeOf(items[1]) {
			t.Fatalf("the second element is %v", list[1])
		}
	}
}

// shared is where a and b, equal trees, hold the same non-empty slice or the same map.
func shared(a, b reflect.Value) (string, bool) {
	if !a.IsValid() || !b.IsValid() {
		return "", false
	}
	if a.Kind() == reflect.Interface {
		return shared(a.Elem(), b.Elem())
	}
	switch a.Kind() {
	case reflect.Slice:
		if a.Len() > 0 && a.Pointer() == b.Pointer() {
			return a.Type().String(), true
		}
		fallthrough
	case reflect.Array:
		for i := range a.Len() {
			if p, ok := shared(a.Index(i), b.Index(i)); ok {
				return p, true
			}
		}
	case reflect.Map:
		if !a.IsNil() && a.Pointer() == b.Pointer() {
			return a.Type().String(), true
		}
		for it := a.MapRange(); it.Next(); {
			if p, ok := shared(it.Value(), b.MapIndex(it.Key())); ok {
				return p, true
			}
		}
	}
	return "", false
}
