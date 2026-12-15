package main

import (
	"encoding/json"
	"fmt"
	"math"
	"reflect"
	"sort"
	"strings"
	"time"

	"github.com/raoh-project/raoh-go"
	"github.com/raoh-project/raoh-go/encode"
)

// The conditions catalog/operations.json puts on the arguments of a form,
// under requires. spec/decoder-language.md says a form that breaks one is not a
// decoder, and a case that holds one is rejected, so no case of the suite
// tells whether raoh-go builds one. Here each condition of each form, on each
// receiver, has a probe that builds a form breaking it, which has to panic
// with what the probe says, and one meeting it at its edge, which has to
// build. A probe builds and never decodes, so a check that waited for the
// input would fail it. The conditions of the catalogue and those the probes
// hold have to be the same, so a condition the specification adds, moves to
// another receiver or drops fails the run until a probe follows it.

// contract is one condition on the arguments of a form: the feature, the
// receiver as the catalogue writes it (list<E>, of which the feature keeps
// only list), empty for a constructor or an encoder, the check, and its
// arguments.
type contract struct {
	feature, receiver, check, args string
}

func (c contract) String() string {
	on := ""
	if c.receiver != "" {
		on = " on " + c.receiver
	}
	return fmt.Sprintf("%s%s requires %s of %s", c.feature, on, c.check, c.args)
}

// contractsOf is every condition of the catalogue operations, the text of
// catalog/operations.json.
func contractsOf(operations []byte) (map[contract]bool, error) {
	type requires []struct {
		Check string   `json:"check"`
		Args  []string `json:"args"`
	}
	type form struct {
		Requires requires `json:"requires"`
	}
	var ops struct {
		Constructors map[string]form `json:"constructors"`
		Fields       map[string]form `json:"fields"`
		Operations   []struct {
			Name      string   `json:"name"`
			Receivers []string `json:"receivers"`
			Requires  requires `json:"requires"`
		} `json:"operations"`
		Encoders   map[string]form `json:"encoders"`
		Properties map[string]form `json:"properties"`
	}
	if err := json.Unmarshal(operations, &ops); err != nil {
		return nil, err
	}
	out := map[contract]bool{}
	add := func(feature, receiver string, r requires) {
		for _, c := range r {
			out[contract{feature, receiver, c.Check, strings.Join(c.Args, ", ")}] = true
		}
	}
	for prefix, forms := range map[string]map[string]form{
		"decoder.": ops.Constructors, "field.": ops.Fields, "encoder.": ops.Encoders, "property.": ops.Properties,
	} {
		for name, f := range forms {
			add(prefix+name, "", f.Requires)
		}
	}
	for _, o := range ops.Operations {
		for _, r := range o.Receivers {
			kind, _, _ := strings.Cut(r, "<")
			if kind == "*" {
				kind = "any"
			}
			add("operation."+kind+"."+o.Name, r, o.Requires)
		}
	}
	return out, nil
}

// probe holds raoh-go to one contract.
type probe struct {
	contract
	says   string // what the panic of breaks says
	breaks func() // builds a form whose arguments break the condition
	meets  func() // builds one whose arguments meet it, at its edge
}

const (
	ordered  = "must not be greater than"
	distinct = "OneOf contains a repeated value"
	nonzero  = "divisor must not be zero"
)

func at(text string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		panic(err)
	}
	return t
}

const noStrict = "has no Strict method"

// strictOf builds the strict form of object, and panics with noStrict when
// its type has no Strict method to build one with.
func strictOf(object any) {
	strict := reflect.ValueOf(object).MethodByName("Strict")
	if !strict.IsValid() {
		panic(fmt.Sprintf("%T %s", object, noStrict))
	}
	strict.Call(nil)
}

var probes = []probe{
	{contract{"operation.int32.range", "int32", "ordered", "min, max"}, ordered,
		func() { raoh.Int32().Range(5, 4) }, func() { raoh.Int32().Range(5, 5) }},
	{contract{"operation.int64.range", "int64", "ordered", "min, max"}, ordered,
		func() { raoh.Int64().Range(0, -1) }, func() { raoh.Int64().Range(-1, -1) }},
	{contract{"operation.float32.range", "float32", "ordered", "min, max"}, ordered,
		func() { raoh.Float32().Range(0, float32(math.Copysign(0, -1))) },
		func() { raoh.Float32().Range(float32(math.Copysign(0, -1)), 0) }},
	{contract{"operation.float64.range", "float64", "ordered", "min, max"}, ordered,
		func() { raoh.Float64().Range(math.NaN(), 1) }, func() { raoh.Float64().Range(math.NaN(), math.NaN()) }},
	{contract{"operation.decimal.range", "decimal", "ordered", "min, max"}, ordered,
		func() { raoh.String().ToDecimal().Range(raoh.MustDecimal("1.01"), raoh.MustDecimal("1")) },
		func() { raoh.String().ToDecimal().Range(raoh.MustDecimal("1.00"), raoh.MustDecimal("1.0")) }},
	{contract{"operation.instant.between", "instant", "ordered", "from, to"}, ordered,
		func() {
			raoh.String().Instant().Between(at("2024-01-01T00:00:00.000000001Z"), at("2024-01-01T00:00:00Z"))
		},
		func() { raoh.String().Instant().Between(at("2024-01-01T00:00:00Z"), at("2024-01-01T00:00:00Z")) }},
	{contract{"operation.date.between", "date", "ordered", "from, to"}, ordered,
		func() { raoh.String().Date().Between(at("2024-01-02T00:00:00Z"), at("2024-01-01T23:59:59Z")) },
		// The time of day is no part of a date.
		func() { raoh.String().Date().Between(at("2024-01-01T23:00:00Z"), at("2024-01-01T00:00:00Z")) }},
	{contract{"operation.time.between", "time", "ordered", "from, to"}, ordered,
		func() { raoh.String().Time().Between(at("2024-01-01T10:00:01Z"), at("2024-01-02T10:00:00Z")) },
		// The date is no part of a time.
		func() { raoh.String().Time().Between(at("2024-01-02T10:00:00Z"), at("2024-01-01T10:00:00Z")) }},
	{contract{"operation.datetime.between", "datetime", "ordered", "from, to"}, ordered,
		func() { raoh.String().DateTime().Between(at("2024-01-01T00:00:01Z"), at("2024-01-01T00:00:00Z")) },
		func() { raoh.String().DateTime().Between(at("2024-01-01T00:00:00Z"), at("2024-01-01T00:00:00Z")) }},
	// 09:00Z is after 10:00+02:00, which is 08:00Z, though its local time is
	// earlier; offset date-times compare by the instant alone.
	{contract{"operation.offset_datetime.between", "offset_datetime", "ordered", "from, to"}, ordered,
		func() {
			raoh.String().OffsetDateTime().Between(at("2024-01-01T09:00:00Z"), at("2024-01-01T10:00:00+02:00"))
		},
		func() {
			raoh.String().OffsetDateTime().Between(at("2024-01-01T10:00:00+01:00"), at("2024-01-01T09:00:00Z"))
		}},
	{contract{"operation.int32.oneOf", "int32", "distinct", "allowed"}, distinct,
		func() { raoh.Int32().OneOf(1, 2, 1) }, func() { raoh.Int32().OneOf(2, 1) }},
	{contract{"operation.int64.oneOf", "int64", "distinct", "allowed"}, distinct,
		func() { raoh.Int64().OneOf(7, 7) }, func() { raoh.Int64().OneOf() }},
	{contract{"operation.float32.oneOf", "float32", "distinct", "allowed"}, distinct,
		func() { raoh.Float32().OneOf(float32(math.NaN()), 1, -float32(math.NaN())) },
		func() { raoh.Float32().OneOf(float32(math.Copysign(0, -1)), 0, float32(math.NaN())) }},
	{contract{"operation.float64.oneOf", "float64", "distinct", "allowed"}, distinct,
		func() { raoh.Float64().OneOf(math.Copysign(0, -1), 1, math.Copysign(0, -1)) },
		func() { raoh.Float64().OneOf(0, math.Copysign(0, -1)) }},
	{contract{"operation.string.oneOf", "string", "distinct", "allowed"}, distinct,
		func() { raoh.String().OneOf("a", "b", "a") }, func() { raoh.String().OneOf("a", "A") }},
	{contract{"operation.int32.multipleOf", "int32", "nonzero", "divisor"}, nonzero,
		func() { raoh.Int32().MultipleOf(0) }, func() { raoh.Int32().MultipleOf(-1) }},
	{contract{"operation.int64.multipleOf", "int64", "nonzero", "divisor"}, nonzero,
		func() { raoh.Int64().MultipleOf(0) }, func() { raoh.Int64().MultipleOf(1) }},
	{contract{"operation.decimal.multipleOf", "decimal", "nonzero", "divisor"}, nonzero,
		func() { raoh.String().ToDecimal().MultipleOf(raoh.MustDecimal("-0.00")) },
		func() { raoh.String().ToDecimal().MultipleOf(raoh.MustDecimal("0.01")) }},
	{contract{"operation.list.containsAll", "list<E>", "nonempty", "elements"}, "needs at least one element",
		func() { raoh.List(raoh.Int64()).ContainsAll() }, func() { raoh.List(raoh.Int64()).ContainsAll(1, 1) }},
	{contract{"operation.string.pattern", "string", "pattern", "regex"}, "not a pattern",
		func() { raoh.String().Pattern(`(a)\1`) }, func() { raoh.String().Pattern(`(a)\d`) }},
	{contract{"decoder.enum", "", "distinct_ascii_fold", "symbols"}, "under ASCII case folding appear twice",
		func() { raoh.EnumOf(map[string]int{"red": 1, "RED": 2}) },
		func() { raoh.EnumOf(map[string]int{"red": 1, "réd": 2}) }},
	// raoh-go refuses a Strict of an object with a Flat by its types: that
	// object has no Strict method, which strictOf checks directly.
	{contract{"decoder.strictObject", "", "named_fields", "fields"}, noStrict,
		func() { strictOf(raoh.Object(raoh.Fields().Field("a", raoh.Int32()).Flat(raoh.Int32()))) },
		func() { strictOf(raoh.Object(raoh.Fields().Field("a", raoh.Int32()).Field("b", raoh.Int32()))) }},
	{contract{"encoder.object", "", "distinct_members", "properties"}, "is owned by entries 0 and 1",
		func() {
			encode.Object(encode.Property("a", func(s string) string { return s }, encode.String()),
				encode.Property("a", func(s string) string { return s }, encode.String()))
		},
		func() {
			encode.Object(encode.Property("a", func(s string) string { return s }, encode.String()),
				encode.Property("A", func(s string) string { return s }, encode.String()))
		}},
}

// panicOf is what f panics with, or "" when it returns.
func panicOf(f func()) (said string) {
	defer func() {
		if r := recover(); r != nil {
			said = fmt.Sprint(r)
		}
	}()
	f()
	return ""
}

// checkRequires holds raoh-go to every condition of the catalogue
// operations with probes: the error lists each condition with no probe, each
// probe of a condition the catalogue does not have, and each probe raoh-go
// fails.
func checkRequires(operations []byte, probes []probe) error {
	wanted, err := contractsOf(operations)
	if err != nil {
		return err
	}
	var wrong []string
	probed := map[contract]bool{}
	for _, p := range probes {
		if probed[p.contract] {
			wrong = append(wrong, p.String()+": probed twice")
		}
		probed[p.contract] = true
		if !wanted[p.contract] {
			wrong = append(wrong, p.String()+": not in the catalogue")
		}
		switch said := panicOf(p.breaks); {
		case said == "":
			wrong = append(wrong, p.String()+": a form that breaks it was built")
		case !strings.Contains(said, p.says):
			wrong = append(wrong, fmt.Sprintf("%s: breaking it panicked with %q, not %q", p, said, p.says))
		}
		if said := panicOf(p.meets); said != "" {
			wrong = append(wrong, fmt.Sprintf("%s: a form that meets it was refused: %s", p, said))
		}
	}
	for c := range wanted {
		if !probed[c] {
			wrong = append(wrong, c.String()+": no probe")
		}
	}
	if len(wrong) == 0 {
		return nil
	}
	sort.Strings(wrong)
	return fmt.Errorf("the requires conditions of the catalogue:\n  %s", strings.Join(wrong, "\n  "))
}
