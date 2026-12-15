package raoh_test

import (
	"errors"
	"math"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/raoh-project/raoh-go"
)

// The pairs of floats whose sameness Go's == gets wrong: -0 and +0 are two
// values, and every NaN, whatever its bits, is one.
var (
	negZero  = math.Copysign(0, -1)
	nan      = math.NaN()
	otherNaN = math.Float64frombits(0xfffc000000000000) // not the bits of math.NaN()
)

// decodeCodes decodes the Go value in and gives the code of each issue: none
// when the decode succeeds. Any other error ends the test, so that a decode
// that stopped is not taken for one that succeeded.
func decodeCodes[T any](t *testing.T, d raoh.Decoder[any, T], in any) ([]string, []raoh.Issue) {
	t.Helper()
	_, err := d.Decode(in)
	if err == nil {
		return nil, nil
	}
	issues, ok := errors.AsType[*raoh.Issues](err)
	if !ok {
		t.Fatalf("decoding %v: %v, not issues", in, err)
	}
	var out []string
	for _, i := range issues.All() {
		out = append(out, i.Code())
	}
	return out, issues.All()
}

// floatCases runs every list operation that compares elements on the pairs
// whose sameness Go's == gets wrong, in both directions. A struct that holds
// a float is the user's own value, not the value model's, and keeps ==, as
// the UniqueBy cases of a struct show.
func floatCases[F float32 | float64](t *testing.T, list func() raoh.ListDecoder[F]) {
	t.Helper()
	z, n, nz, nn, on := F(0), F(1), F(negZero), F(nan), F(otherNaN)
	cases := []struct {
		name string
		d    raoh.ListDecoder[F]
		in   []any
		want []string
	}{
		{"ContainsAll(-0) of [+0]", list().ContainsAll(nz), []any{z}, []string{raoh.CodeMissingElements}},
		{"ContainsAll(+0) of [-0]", list().ContainsAll(z), []any{nz}, []string{raoh.CodeMissingElements}},
		{"ContainsAll(NaN) of [NaN]", list().ContainsAll(nn), []any{on}, nil},
		{"Contains(-0) of [+0]", list().Contains(nz), []any{z}, []string{raoh.CodeMissingElement}},
		{"Contains(+0) of [-0]", list().Contains(z), []any{nz}, []string{raoh.CodeMissingElement}},
		{"Contains(NaN) of [NaN]", list().Contains(nn), []any{on}, nil},
		{"Unique of [+0, -0]", list().Unique(), []any{z, nz}, nil},
		{"Unique of [-0, +0]", list().Unique(), []any{nz, z}, nil},
		{"Unique of [NaN, NaN]", list().Unique(), []any{nn, on}, []string{raoh.CodeDuplicateElement}},
		{"UniqueBy of [+0, -0]", list().UniqueBy(func(v F) F { return v }), []any{z, nz}, nil},
		{"UniqueBy of [NaN, NaN]", list().UniqueBy(func(v F) F { return v }), []any{nn, on}, []string{raoh.CodeDuplicateElement}},
		{"UniqueBy a struct of [+0, -0]", list().UniqueBy(func(v F) struct{ v F } { return struct{ v F }{v} }), []any{z, nz}, []string{raoh.CodeDuplicateElement}},
		{"UniqueBy a struct of [NaN, NaN]", list().UniqueBy(func(v F) struct{ v F } { return struct{ v F }{v} }), []any{nn, on}, nil},
		{"Unique of [1, 1]", list().Unique(), []any{n, n}, []string{raoh.CodeDuplicateElement}},
	}
	for _, c := range cases {
		if got, _ := decodeCodes(t, c.d.Decoder, c.in); !slices.Equal(got, c.want) {
			t.Errorf("%T %s: %v, want %v", z, c.name, got, c.want)
		}
	}
}

func TestListOperationsCompareFloatsAsTheValueModelDoes(t *testing.T) {
	floatCases(t, func() raoh.ListDecoder[float64] { return raoh.List(raoh.Float64()) })
	floatCases(t, func() raoh.ListDecoder[float32] { return raoh.List(raoh.Float32()) })
}

// Every method of ListDecoder that is not a Decoder's has to be named here, as
// one floatCases runs or as one that compares no elements, so that a new
// operation that compares elements is not left out of floatCases.
func TestEveryListOperationIsClassedByWhetherItComparesElements(t *testing.T) {
	compares := []string{"Contains", "ContainsAll", "Unique", "UniqueBy"}
	comparesNone := []string{"Message", "MaxSize", "MinSize", "NonEmpty", "Size"}
	inherited := reflect.TypeFor[raoh.Decoder[any, []float64]]()
	list := reflect.TypeFor[raoh.ListDecoder[float64]]()
	for i := range list.NumMethod() {
		name := list.Method(i).Name
		if _, ok := inherited.MethodByName(name); ok {
			continue
		}
		if !slices.Contains(compares, name) && !slices.Contains(comparesNone, name) {
			t.Errorf("ListDecoder.%s: say whether it compares elements, and if it does, run it in floatCases", name)
		}
	}
}

// An offset date-time is the same value as another with the same date, time
// and offset, whatever *time.Location holds the offset, and not the same as
// the same instant at another offset.
func TestListOperationsCompareOffsetDateTimesAsTheValueModelDoes(t *testing.T) {
	list := raoh.List(raoh.String().OffsetDateTime())
	at := time.Date(2020, 1, 1, 0, 0, 0, 0, time.FixedZone("CET", 3600))
	cases := []struct {
		name string
		d    raoh.ListDecoder[time.Time]
		in   []any
		want []string
	}{
		{"Unique of one value twice", list.Unique(), []any{"2020-01-01T00:00+05:30", "2020-01-01T00:00+05:30"}, []string{raoh.CodeDuplicateElement}},
		{"Unique of Z and +00:00", list.Unique(), []any{"2020-01-01T00:00Z", "2020-01-01T00:00+00:00"}, []string{raoh.CodeDuplicateElement}},
		{"Unique of one instant at two offsets", list.Unique(), []any{"2020-01-01T00:00+01:00", "2019-12-31T23:00Z"}, nil},
		{"Contains", list.Contains(at), []any{"2020-01-01T00:00+01:00"}, nil},
		{"Contains of the instant at another offset", list.Contains(at), []any{"2019-12-31T23:00Z"}, []string{raoh.CodeMissingElement}},
		{"ContainsAll", list.ContainsAll(at), []any{"2020-01-01T00:00+01:00"}, nil},
	}
	for _, c := range cases {
		if got, _ := decodeCodes(t, c.d.Decoder, c.in); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// What an issue lists keeps the order and the repeats it had: missing in the
// order given, as many times as given, and duplicates in the order each first
// repeats.
func TestSamenessKeepsTheOrderOfWhatAnIssueLists(t *testing.T) {
	_, issues := decodeCodes(t, raoh.List(raoh.Float64()).ContainsAll(negZero, 1, negZero, 2).Decoder, []any{0.0, 1.0})
	if got := issues[0].Message(raoh.English); got != "must contain all of [-0.0, 1.0, -0.0, 2.0] (missing: [-0.0, -0.0, 2.0])" {
		t.Error(got)
	}
	_, issues = decodeCodes(t, raoh.List(raoh.Float64()).Unique().Decoder, []any{1.0, nan, 1.0, otherNaN, nan})
	if got := issues[0].Message(raoh.English); got != "must not contain duplicates: [1.0, NaN]" {
		t.Error(got)
	}
}
