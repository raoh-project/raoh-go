package raoh_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/raoh-project/raoh-go"
)

type namedString string

// inputs are Go values of every kind a decoder can be handed, with the kind
// KindOf gives and the actual a type_mismatch names.
func inputs(t *testing.T) []struct {
	name   string
	v      any
	kind   raoh.Kind
	actual string
} {
	t.Helper()
	written, err := raoh.DecodeJSON([]byte(`{"a":1}`),
		raoh.NewDecoder(func(in any) (any, error) { return in, nil }))
	if err != nil {
		t.Fatal(err)
	}
	return []struct {
		name   string
		v      any
		kind   raoh.Kind
		actual string
	}{
		{"null", nil, raoh.KindNull, "null"},
		{"true", true, raoh.KindBoolean, "boolean"},
		{"string", "a", raoh.KindString, "string"},
		{"named string", namedString("a"), raoh.KindString, "string"},
		{"non-UTF-8 string", string([]byte{0xff}), raoh.KindUnknown, "non-UTF-8 string"},
		{"json.Number", json.Number("1.50"), raoh.KindNumber, "number"},
		{"json.Number past a float64", json.Number("1e400"), raoh.KindNumber, "number"},
		{"json.Number of no number", json.Number("NaN"), raoh.KindUnknown, "json.Number that is not a JSON number"},
		{"int8", int8(-1), raoh.KindNumber, "number"},
		{"uint64", uint64(math.MaxUint64), raoh.KindNumber, "number"},
		{"time.Duration", time.Second, raoh.KindNumber, "number"},
		{"float32", float32(0.1), raoh.KindNumber, "number"},
		{"negative zero", math.Copysign(0, -1), raoh.KindNumber, "number"},
		{"NaN", math.NaN(), raoh.KindNumber, "number"},
		{"infinity", math.Inf(1), raoh.KindNumber, "number"},
		{"empty array", []any{}, raoh.KindArray, "array"},
		{"nil array", []any(nil), raoh.KindArray, "array"},
		{"array", []any{"x"}, raoh.KindArray, "array"},
		{"empty map", map[string]any{}, raoh.KindObject, "object"},
		{"nil map", map[string]any(nil), raoh.KindUnknown, "unknown"},
		{"map with a non-UTF-8 key", map[string]any{"\xff": 1}, raoh.KindUnknown, "map with a non-UTF-8 key"},
		{"JSONObject", written, raoh.KindObject, "object"},
		{"nil JSONObject", (*raoh.JSONObject)(nil), raoh.KindUnknown, "unknown"},
		{"bytes", []byte{1}, raoh.KindBytes, "byte[]"},
		{"slice of strings", []string{"a"}, raoh.KindUnknown, "unknown"},
		{"struct", struct{}{}, raoh.KindUnknown, "unknown"},
		{"time.Time", time.Time{}, raoh.KindUnknown, "unknown"},
	}
}

func TestEachValueIsOfOneKind(t *testing.T) {
	for _, c := range inputs(t) {
		if got := raoh.KindOf(c.v); got != c.kind {
			t.Errorf("%s: KindOf = %v, want %v", c.name, got, c.kind)
		}
		if got := raoh.ActualOf(c.v); got != c.actual {
			t.Errorf("%s: ActualOf = %q, want %q", c.name, got, c.actual)
		}
	}
}

// A json.Number is a number when its text is a JSON number, whatever value that
// writes, and not otherwise: each text that is none breaks one rule of the
// grammar.
func TestAJSONNumberIsANumberByItsText(t *testing.T) {
	for _, text := range []string{"0", "-0", "1.50", "0.0e-0", "1E+2", "123456789012345678901234567890"} {
		if raoh.KindOf(json.Number(text)) != raoh.KindNumber {
			t.Errorf("%q is no number", text)
		}
	}
	for _, text := range []string{"", "-", "+1", "01", "-01", ".5", "1.", "1e", "1e+", "1.e1", "0x10", "1_000", " 1", "1 ", "NaN", "Infinity"} {
		if raoh.KindOf(json.Number(text)) != raoh.KindUnknown {
			t.Errorf("%q is a number", text)
		}
	}
}

// refusedForItsKind reports whether a decoder refused its input as not of the
// kind it reads: required, or a type_mismatch that names what it found.
func refusedForItsKind(err error) bool {
	if err == nil {
		return false
	}
	issues, ok := errors.AsType[*raoh.Issues](err)
	if !ok {
		return true
	}
	for _, i := range issues.All() {
		if i.Path().String() != "" {
			continue
		}
		if _, named := i.Meta()["actual"]; i.Code() == raoh.CodeRequired || named {
			return true
		}
	}
	return false
}

// A value is of a kind exactly when the reader of that kind reads it, and
// exactly when the decoder of that kind takes it as its kind: there is no
// second reading for the kind to disagree with.
func TestTheKindIsWhatTheReadersAndTheDecodersRead(t *testing.T) {
	anything := raoh.NewDecoder(func(in any) (any, error) { return in, nil })
	for _, c := range inputs(t) {
		kind := raoh.KindOf(c.v)
		_, isBool := raoh.AsBool(c.v)
		_, isNumber := raoh.AsNumber(c.v)
		_, isString := raoh.AsString(c.v)
		_, isArray := raoh.AsArray(c.v)
		_, isObject := raoh.AsObject(c.v)
		_, isBytes := raoh.AsBytes(c.v)
		read := map[raoh.Kind]bool{
			raoh.KindBoolean: isBool, raoh.KindNumber: isNumber, raoh.KindString: isString,
			raoh.KindArray: isArray, raoh.KindObject: isObject, raoh.KindBytes: isBytes,
		}
		_, boolErr := raoh.Bool().Decode(c.v)
		_, numberErr := raoh.Float64().Decode(c.v)
		_, stringErr := raoh.String().Decode(c.v)
		_, arrayErr := raoh.List(anything).Decode(c.v)
		_, objectErr := raoh.Dict(anything).Decode(c.v)
		_, bytesErr := raoh.Bytes().Decode(c.v)
		taken := map[raoh.Kind]bool{
			raoh.KindBoolean: !refusedForItsKind(boolErr), raoh.KindNumber: !refusedForItsKind(numberErr),
			raoh.KindString: !refusedForItsKind(stringErr), raoh.KindArray: !refusedForItsKind(arrayErr),
			raoh.KindObject: !refusedForItsKind(objectErr), raoh.KindBytes: !refusedForItsKind(bytesErr),
		}
		for k, got := range read {
			if got != (kind == k) {
				t.Errorf("%s: the reader of %v reads it is %v, but its kind is %v", c.name, k, got, kind)
			}
			if taken[k] != (kind == k) {
				t.Errorf("%s: the decoder of %v takes it is %v, but its kind is %v", c.name, k, taken[k], kind)
			}
		}
	}
}

// The JSONObject of a map holds the members the map had: its names and its
// members agree whatever the map is given after.
func TestAnObjectReadFromAMapKeepsItsMembers(t *testing.T) {
	m := map[string]any{"id": 1}
	o, _ := raoh.AsObject(m)
	m["extra"] = 2
	if _, ok := o.Get("extra"); ok || o.Len() != 1 {
		t.Errorf("%d members, extra among them %v", o.Len(), ok)
	}
}

// Telling an object reads its keys and makes nothing: the sorted names are
// AsObject's to make.
func TestTellingAnObjectMakesNothing(t *testing.T) {
	m := map[string]any{"a": 1, "b": 2, "c": 3}
	if n := testing.AllocsPerRun(10, func() { raoh.KindOf(m) }); n != 0 {
		t.Errorf("KindOf allocates %v times", n)
	}
}

// A number is given in the representation it was handed over in, by exactly
// one of its readers.
func TestANumberIsReadInTheRepresentationItWasHandedOverIn(t *testing.T) {
	for _, c := range []struct {
		v    any
		text string
		bits int
	}{
		{json.Number("1.50"), "1.50", 0},
		{int8(-1), "-1", 0},
		{uint64(math.MaxUint64), "18446744073709551615", 0},
		{float32(0.1), "", 32},
		{math.Copysign(0, -1), "", 64},
	} {
		n, ok := raoh.AsNumber(c.v)
		if !ok {
			t.Fatalf("%v is no number", c.v)
		}
		text, isText := n.Text()
		integer, isInteger := n.Integer()
		f, bits, isFloat := n.Float()
		answered := 0
		for _, ok := range []bool{isText, isInteger, isFloat} {
			if ok {
				answered++
			}
		}
		if answered != 1 {
			t.Errorf("%v: %d readers answer", c.v, answered)
		}
		switch {
		case isText && text != c.text:
			t.Errorf("%v: Text = %q", c.v, text)
		case isInteger && integer.String() != c.text:
			t.Errorf("%v: Integer = %v", c.v, integer)
		case isFloat && (bits != c.bits || f != reflectFloat(c.v)):
			t.Errorf("%v: Float = %v, %d", c.v, f, bits)
		}
	}
	var zero raoh.Number
	_, isText := zero.Text()
	_, isInteger := zero.Integer()
	if _, _, isFloat := zero.Float(); isText || isInteger || isFloat {
		t.Errorf("the zero Number answers: %v %v %v", isText, isInteger, isFloat)
	}
}

func reflectFloat(v any) float64 {
	switch f := v.(type) {
	case float32:
		return float64(f)
	case float64:
		return f
	}
	return math.NaN()
}
