package raoh

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"iter"
	"maps"
	"math/big"
	"reflect"
	"slices"
	"unicode/utf8"

	notation199x "github.com/raoh-project/notation-199x/go"
)

// The input a decoder is handed is one of these values, and a decoder written
// with NewDecoder sees the same:
//
//   - nil, for null
//   - a missing member, which [IsMissing] tells apart from null; only the
//     decoder of an object's field is handed one
//   - a boolean: a value of any type whose underlying type is bool
//   - a string: a value of any type whose underlying type is string, except
//     json.Number
//   - a number: a json.Number that holds a JSON number, or a value of any
//     integer or float type, named types such as time.Duration included
//   - an array: a value of any type whose underlying type is []any
//   - bytes: a value of any type whose underlying type is []byte, which only
//     [Bytes] reads; DecodeJSON never gives one
//   - an object: a value of any type whose underlying type is map[string]any
//     and whose keys are all UTF-8, or a *JSONObject, which DecodeJSON gives
//     to keep the members in the order written; [AsObject] reads either
//
// These include the values encoding/json gives when it decodes into an any,
// with or without UseNumber, and DecodeJSON gives no others: it keeps each
// number as written, as a json.Number, and each object as a *JSONObject.
//
// [KindOf] says which of these a value is, and [AsBool], [AsString],
// [AsNumber], [AsArray], [AsObject] and [AsBytes] read what each holds. Every
// decoder reads its input through these and nothing else, so code that hands
// Go values on to another reader of the input model reads them as the
// decoders do by asking the same.

// Kind is what a Go value is as input, as [KindOf] reads it.
type Kind int

// The kinds of input. KindMissing, KindNull and the kinds of the input model
// are those the Raoh Specification names; KindBytes is a []byte, which only
// [Bytes] reads; KindUnknown is a value the input model has no place for.
// A decoder of a scalar, a list or a dict refuses a value of another kind, null
// as required and any other as type_mismatch with the actual [ActualOf] gives,
// and a field of an Object read with a decoder does the same at its member. A
// decoder that reads no kind, such as one made with NewDecoder or Fallback, or
// an Object of optional fields only, may take a value of KindUnknown.
const (
	KindUnknown Kind = iota
	KindMissing
	KindNull
	KindBoolean
	KindNumber
	KindString
	KindArray
	KindObject
	KindBytes
)

// String returns the word an issue's actual uses for a value of the kind.
func (k Kind) String() string {
	switch k {
	case KindMissing:
		return "missing"
	case KindNull:
		return "null"
	case KindBoolean:
		return "boolean"
	case KindNumber:
		return "number"
	case KindString:
		return "string"
	case KindArray:
		return "array"
	case KindObject:
		return "object"
	case KindBytes:
		return "byte[]"
	}
	return "unknown"
}

// KindOf returns the kind of v. It is read from the readers of the kinds and
// from nothing else, an object from what AsObject tells one by before it
// sorts the names, so v is of a kind exactly when the reader of that kind
// reads it.
func KindOf(v any) Kind {
	if IsMissing(v) {
		return KindMissing
	}
	if v == nil {
		return KindNull
	}
	if _, ok := AsBool(v); ok {
		return KindBoolean
	}
	if _, ok := AsNumber(v); ok {
		return KindNumber
	}
	if _, ok := AsString(v); ok {
		return KindString
	}
	if _, ok := AsArray(v); ok {
		return KindArray
	}
	if objectIn(v).isObject() {
		return KindObject
	}
	if _, ok := AsBytes(v); ok {
		return KindBytes
	}
	return KindUnknown
}

// ActualOf returns what an issue's actual says v is: the word of its kind,
// and for a string that is not UTF-8, which is no string of the input model,
// "non-UTF-8 string", for a map[string]any with a key that is not UTF-8,
// "map with a non-UTF-8 key", and for a json.Number that holds no JSON number,
// "json.Number that is not a JSON number".
func ActualOf(v any) string {
	k := KindOf(v)
	if k == KindUnknown {
		if _, ok := plain(v).(string); ok {
			return "non-UTF-8 string"
		}
		if objectIn(v).malformed {
			return mapWithNonUTF8Key
		}
		if _, ok := plain(v).(json.Number); ok {
			return "json.Number that is not a JSON number"
		}
	}
	return k.String()
}

// AsBool returns v as a boolean if it is one: a value of any type whose
// underlying type is bool.
func AsBool(v any) (bool, bool) {
	b, ok := plain(v).(bool)
	return b, ok
}

// AsString returns v as a string if it is one: a value of any type whose
// underlying type is string and that holds UTF-8. A Go string holding other
// bytes is no string of the input model.
func AsString(v any) (string, bool) {
	s, ok := plain(v).(string)
	if !ok || notation199x.InvalidUTF8At(s) >= 0 {
		return "", false
	}
	return s, true
}

// AsArray returns v as the []any of the input model if it is an array: a
// value of any type whose underlying type is []any, nil included.
func AsArray(v any) ([]any, bool) {
	a, ok := plain(v).([]any)
	return a, ok
}

// AsBytes returns v as a []byte if it is one: a value of any type whose
// underlying type is []byte. It is not copied.
func AsBytes(v any) ([]byte, bool) {
	b, ok := plain(v).([]byte)
	return b, ok
}

// Number is a number as it was handed over: the text of a JSON number, an
// integer, or a binary floating-point value. Decoders read the three
// differently, and none is turned into another: a float64 that is an integer
// is read by an integer decoder where the text of it with a fraction is not,
// and is read by DecimalNumber with the scale of its shortest decimal, so no
// text stands for it. Of a Number [AsNumber] gives, exactly one of
// [Number.Text], [Number.Integer] and [Number.Float] answers; of the zero
// Number, none does.
type Number struct {
	// v is a json.Number, an int64, a uint64, a float32 or a float64.
	v any
}

// isJSONNumber reports whether s is a JSON number, all of it and nothing
// around it: -?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?. It reads the text
// only, so a number of any size or exponent is one.
func isJSONNumber(s string) bool {
	i := 0
	digits := func() bool {
		start := i
		for i < len(s) && isDigit(s[i]) {
			i++
		}
		return i > start
	}
	if i < len(s) && s[i] == '-' {
		i++
	}
	switch {
	case i < len(s) && s[i] == '0':
		i++
	case !digits():
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		if !digits() {
			return false
		}
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		i++
		if i < len(s) && (s[i] == '+' || s[i] == '-') {
			i++
		}
		if !digits() {
			return false
		}
	}
	return i == len(s)
}

// AsNumber returns v as a Number if it is one: a json.Number that holds a JSON
// number, or a value of any integer or float type. A json.Number is a string
// that nothing checks, so one holding other text, such as NaN, 0x10 or +1, is
// no number of the input model, as a string that is not UTF-8 is no string of
// it. Whether a JSON number fits a type, as 1e400 does not fit a float64, is
// for the decoder of that type to say; and a float64 NaN or infinity, which is
// a value of the type and no text, is a number here.
func AsNumber(v any) (Number, bool) {
	switch n := plain(v).(type) {
	case json.Number:
		if !isJSONNumber(string(n)) {
			return Number{}, false
		}
		return Number{n}, true
	case int64, uint64, float32, float64:
		return Number{n}, true
	case int:
		return Number{int64(n)}, true
	case int8:
		return Number{int64(n)}, true
	case int16:
		return Number{int64(n)}, true
	case int32:
		return Number{int64(n)}, true
	case uint:
		return Number{uint64(n)}, true
	case uint8:
		return Number{uint64(n)}, true
	case uint16:
		return Number{uint64(n)}, true
	case uint32:
		return Number{uint64(n)}, true
	case uintptr:
		return Number{uint64(n)}, true
	}
	return Number{}, false
}

// Text returns the text of a number handed over as a json.Number.
func (n Number) Text() (string, bool) {
	t, ok := n.v.(json.Number)
	return string(t), ok
}

// Integer returns a number handed over as a value of an integer type.
func (n Number) Integer() (*big.Int, bool) {
	switch i := n.v.(type) {
	case int64:
		return big.NewInt(i), true
	case uint64:
		return new(big.Int).SetUint64(i), true
	}
	return nil, false
}

// Float returns a number handed over as a float32 or a float64, with the
// number of bits of its type. A float32 is given exactly, as a float64.
func (n Number) Float() (f float64, bits int, ok bool) {
	switch x := n.v.(type) {
	case float32:
		return float64(x), 32, true
	case float64:
		return x, 64, true
	}
	return 0, 0, false
}

// JSONObject is an object with its members in the order they were written.
// It is read only.
type JSONObject struct {
	names  []string
	values map[string]any
}

// AsObject returns v as a JSONObject if v is an object: a *JSONObject as it
// is, or a map[string]any with its members in the order of Go strings. A map
// with a key that is not UTF-8 is no object of the input model, whose member
// names are text, as a string that is not UTF-8 is no string of it.
//
// The JSONObject of a map holds the members the map had when AsObject read
// it, in a map of its own: a member added to or removed from the map later is
// not one of its members, so its names and its members always agree. The
// values are the map's own, as AsArray gives the slice itself.
func AsObject(v any) (*JSONObject, bool) {
	s := objectIn(v)
	s.members = maps.Clone(s.members)
	return s.read(), s.isObject()
}

// objectShape is what a value is as an object of the input model: a
// *JSONObject, or the members of a map[string]any, where it is one; and
// whether it is a map[string]any with a key that is not UTF-8, shaped as an
// object but none of the input model. It is where a value is recognised as an
// object, and KindOf, ActualOf, AsObject and readObject all ask it.
type objectShape struct {
	object    *JSONObject
	members   map[string]any
	malformed bool
}

// objectIn is v as objectShape says. It reads each key of a map once, and
// sorts nothing: telling an object costs no more than its keys.
func objectIn(v any) objectShape {
	switch o := plain(v).(type) {
	case *JSONObject:
		return objectShape{object: o}
	case map[string]any:
		if o == nil {
			return objectShape{}
		}
		for k := range o {
			if !isText(k) {
				return objectShape{malformed: true}
			}
		}
		return objectShape{members: o}
	}
	return objectShape{}
}

func (s objectShape) isObject() bool { return s.object != nil || s.members != nil }

// read is the object, its member names sorted, or nil where there is none.
func (s objectShape) read() *JSONObject {
	if s.members == nil {
		return s.object
	}
	names := make([]string, 0, len(s.members))
	for k := range s.members {
		names = append(names, k)
	}
	slices.Sort(names)
	return &JSONObject{names, s.members}
}

// mapWithNonUTF8Key is what ActualOf names a map[string]any with a key that is
// not UTF-8.
const mapWithNonUTF8Key = "map with a non-UTF-8 key"

// readObject reads in where a decoder reads the members of an object: the
// members where in is an object, none where it is no object, and, where in is
// a map[string]any with a key that is not UTF-8, the type_mismatch at at that
// refuses it. Such a map is shaped as an object but is none of the input model,
// and a decoder that reads what is no object as having no members, as Strict
// and an Object of optional fields do, would read it so and pass over the
// members it has: so every decoder that reads members refuses it where it reads
// them, as one that reads an object refuses what is none.
func readObject(in any, at Path) (*JSONObject, *Issue) {
	s := objectIn(in)
	if s.malformed {
		i := s.refusal(in).At(at)
		return nil, &i
	}
	return s.read(), nil
}

// refusal is the issue of a decoder of an object that is given in, which s,
// what objectIn told of in, says is no object: a value of another kind as
// ActualOf names it, and a map whose key is not UTF-8 as s knows it already,
// without reading its keys again.
func (s objectShape) refusal(in any) Issue {
	if s.malformed {
		return mismatch("object", mapWithNonUTF8Key)
	}
	return unexpected("object", in)
}

// Len returns the number of members.
func (o *JSONObject) Len() int { return len(o.names) }

// Keys returns the names of the members in order.
func (o *JSONObject) Keys() []string { return slices.Clone(o.names) }

// Get returns the member name.
func (o *JSONObject) Get(name string) (any, bool) {
	v, ok := o.values[name]
	return v, ok
}

// All returns the members in order.
func (o *JSONObject) All() iter.Seq2[string, any] {
	return func(yield func(string, any) bool) {
		for _, k := range o.names {
			if !yield(k, o.values[k]) {
				return
			}
		}
	}
}

// MarshalJSON writes o as a JSON object with its members in order, so that
// encoding/json writes a *JSONObject, alone or inside a []any or a
// map[string]any, back as JSON. Names and values are written as encoding/json
// writes them; a json.Number is written as it was written.
func (o *JSONObject) MarshalJSON() ([]byte, error) {
	return jsonv2.Marshal(o, json.DefaultOptionsV1())
}

// MarshalJSONTo writes o as [JSONObject.MarshalJSON] does, for encoding/json/v2.
// The members' values are written with enc, so its options reach them.
func (o *JSONObject) MarshalJSONTo(enc *jsontext.Encoder) error {
	if err := enc.WriteToken(jsontext.BeginObject); err != nil {
		return err
	}
	for _, name := range o.names {
		if err := enc.WriteToken(jsontext.String(name)); err != nil {
			return err
		}
		if err := jsonv2.MarshalEncode(enc, o.values[name]); err != nil {
			return err
		}
	}
	return enc.WriteToken(jsontext.EndObject)
}

// member returns the member name, or the missing member when there is none.
func (o *JSONObject) member(name string) any {
	if v, ok := o.values[name]; ok {
		return v
	}
	return missing
}

// missingValue is what a field's decoder is handed when its member is not
// there.
type missingValue struct{}

var missing any = missingValue{}

// IsMissing reports whether v is a member that is not there, as the decoder of
// an object's field is handed one, rather than null or a value.
func IsMissing(v any) bool { return v == missing }

// isNull reports whether v is null or a missing member.
func isNull(v any) bool {
	return v == nil || v == missing
}

var (
	anySlice  = reflect.TypeFor[[]any]()
	byteSlice = reflect.TypeFor[[]byte]()
	anyMap    = reflect.TypeFor[map[string]any]()
)

// plain returns v as a value of the predeclared type the input model reads it
// as: a named boolean, string or number type as bool, string, int64, uint64,
// float32 or float64, and a named []byte, []any or map[string]any as the
// unnamed type. Any other value is returned as it is.
func plain(v any) any {
	switch v.(type) {
	case nil, missingValue, bool, string, json.Number,
		int, int8, int16, int32, int64, uint, uint8, uint16, uint32, uint64, uintptr, float32, float64,
		[]any, map[string]any, *JSONObject:
		return v
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool()
	case reflect.String:
		return rv.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return rv.Uint()
	case reflect.Float32:
		return float32(rv.Float())
	case reflect.Float64:
		return rv.Float()
	case reflect.Slice:
		if rv.Type().ConvertibleTo(byteSlice) {
			return rv.Convert(byteSlice).Interface()
		}
		if rv.Type().ConvertibleTo(anySlice) {
			return rv.Convert(anySlice).Interface()
		}
	case reflect.Map:
		if rv.Type().ConvertibleTo(anyMap) {
			return rv.Convert(anyMap).Interface()
		}
	}
	return v
}

// unexpected is required for a null or missing value and type_mismatch with
// expected and actual for anything else.
func unexpected(expected string, v any) Issue {
	if isNull(v) {
		return NewIssue(CodeRequired)
	}
	return mismatch(expected, ActualOf(v))
}

// mismatch is the type_mismatch of a value actual names where expected was
// wanted, for a caller that knows already what the value is.
func mismatch(expected, actual string) Issue {
	return NewIssue(CodeTypeMismatch).WithMeta("expected", expected).WithMeta("actual", actual)
}

// DecodeJSON parses data as JSON and decodes it with d. Text that is not JSON
// is one invalid_format issue at the root, under the message key
// invalid_format.json, with the line and column where it stopped being JSON.
// Numbers are kept as written and object members in the order written.
func DecodeJSON[T any](data []byte, d DecoderOf[T]) (T, error) {
	dec := decoderOf(d, "DecodeJSON", "d")
	v, issue := parseJSON(data)
	if issue != nil {
		var zero T
		return zero, &Issues{items: []Issue{*issue}}
	}
	return dec.Decode(v)
}

// ErrInputTooLarge is the error DecodeJSONFrom returns, wrapped, when the
// input is longer than its limit.
var ErrInputTooLarge = errors.New("raoh: input too large")

// DecodeJSONFrom reads r and decodes it as [DecodeJSON] does, reading at most
// limit bytes. Input longer than that is not decoded: the error wraps
// [ErrInputTooLarge], and is not an *Issues, so that an HTTP handler can answer
// 413 rather than 400. An error reading r is returned as it is.
//
// The limit is required because the value a decoder reads is built in memory,
// and takes memory in proportion to the input whether the text is read at once
// or as a stream; a bound on the input is what bounds it.
func DecodeJSONFrom[T any](r io.Reader, limit int64, d DecoderOf[T]) (T, error) {
	var zero T
	if limit < 0 {
		panic("raoh: negative limit")
	}
	dec := decoderOf(d, "DecodeJSONFrom", "d")
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return zero, err
	}
	// The input is over the limit when a byte follows the limit's worth. It
	// is read rather than counted as limit+1, which overflows for the
	// largest limit.
	if int64(len(data)) == limit {
		switch _, err := io.ReadFull(r, make([]byte, 1)); {
		case err == nil:
			return zero, fmt.Errorf("%w: more than %d bytes", ErrInputTooLarge, limit)
		case err != io.EOF:
			return zero, err
		}
	}
	return DecodeJSON(data, dec)
}

func parseJSON(data []byte) (any, *Issue) {
	dec := jsontext.NewDecoder(bytes.NewReader(data))
	v, err := readJSON(dec)
	if err == nil {
		if _, next := dec.ReadToken(); next != io.EOF {
			err = next
			if err == nil {
				err = errors.New("raoh: text after the JSON value")
			}
		}
	}
	if err == nil {
		return v, nil
	}
	offset := dec.InputOffset()
	if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		offset = se.ByteOffset
	}
	line, column := position(data, int(min(offset, int64(len(data)))))
	i := NewIssue(CodeInvalidFormat).WithMessageKey(KeyInvalidFormatJSON).
		WithMeta("line", line).WithMeta("column", column)
	return nil, &i
}

func readJSON(dec *jsontext.Decoder) (any, error) {
	switch dec.PeekKind() {
	case '{':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		obj := &JSONObject{values: map[string]any{}}
		for dec.PeekKind() != '}' {
			tok, err := dec.ReadToken()
			if err != nil {
				return nil, err
			}
			// A token is voided by the next read, so its text is taken first.
			name := tok.String()
			v, err := readJSON(dec)
			if err != nil {
				return nil, err
			}
			obj.names = append(obj.names, name)
			obj.values[name] = v
		}
		_, err := dec.ReadToken()
		return obj, err
	case '[':
		if _, err := dec.ReadToken(); err != nil {
			return nil, err
		}
		items := []any{}
		for dec.PeekKind() != ']' {
			v, err := readJSON(dec)
			if err != nil {
				return nil, err
			}
			items = append(items, v)
		}
		_, err := dec.ReadToken()
		return items, err
	}
	tok, err := dec.ReadToken()
	if err != nil {
		return nil, err
	}
	switch tok.Kind() {
	case 'n':
		return nil, nil
	case 't':
		return true, nil
	case 'f':
		return false, nil
	case '"':
		return tok.String(), nil
	case '0':
		return json.Number(tok.String()), nil
	}
	return nil, errors.New("raoh: unexpected JSON token " + tok.String())
}

// position returns the line and column, both counted from 1, of the byte at
// offset. The column counts characters.
func position(data []byte, offset int) (line, column int) {
	before := data[:offset]
	line = bytes.Count(before, []byte("\n")) + 1
	lineStart := bytes.LastIndexByte(before, '\n') + 1
	return line, utf8.RuneCount(before[lineStart:]) + 1
}
