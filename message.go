package raoh

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Resolver writes the sentence for an issue that has no custom message.
// [Issue.Message] calls it only when the issue carries none, so a resolver
// does not look for one.
type Resolver interface {
	Resolve(Issue) string
}

// ResolverFunc is a function used as a [Resolver].
type ResolverFunc func(Issue) string

// Resolve calls f.
func (f ResolverFunc) Resolve(i Issue) string { return f(i) }

// Messages is a catalogue of message templates keyed by message key or code,
// over the catalogue it falls back to.
//
// A catalogue is a stack of layers, most specific first, as Raoh for Java's
// ResourceBundleMessageResolver reads a locale's .properties file before its
// parent's. An issue is looked up in one layer at a time: by its message key,
// then by its code, and only when neither gives a sentence in the next layer
// down. So a layer that translates just invalid_format wins over a refined key
// such as invalid_format.email in the layer beneath it. A template's {name}
// placeholders are filled from the issue's metadata; a template naming an entry
// the metadata lacks is passed over. When no template fits, the sentence is
// "validation failed: <code>".
//
// A Messages is not changed once made; the methods that add to it return a new
// one.
type Messages struct {
	templates map[string]string
	parent    *Messages
}

var (
	//go:embed messages/en.properties
	englishProperties string
	//go:embed messages/ja.properties
	japaneseProperties string
)

// English is the English catalogue of the Raoh Specification, which Raoh for
// Java ships, word for word, under a layer of this package's own: the template
// for invalid_format.json, for text that is not JSON, which the specification
// leaves outside its input model. The layer is over the catalogue so that its
// key is found before the catalogue's invalid_format. [Issues.Error] writes
// its messages with it.
var English = mustProperties(englishProperties).WithOverrides(map[string]string{
	KeyInvalidFormatJSON: "not valid JSON",
})

// Japanese is the Japanese catalogue of the Raoh Specification, under this
// package's own Japanese templates and over [English].
var Japanese = mustProperties(japaneseProperties).WithOverrides(map[string]string{
	KeyInvalidFormatJSON: "JSONとして読めません",
}).FallingBackTo(English)

func mustProperties(text string) *Messages {
	m, err := ParseProperties(text)
	if err != nil {
		panic(err)
	}
	return m
}

// ParseProperties reads a catalogue written as Java's Properties.load reads a
// .properties file, such as the messages*.properties of Raoh for Java: one
// raoh.<key>=<template> per entry, \uXXXX escapes and continued lines
// included. The raoh. prefix is optional. The catalogue falls back to nothing;
// give it one with [Messages.FallingBackTo].
func ParseProperties(text string) (*Messages, error) {
	pairs, err := loadProperties(text)
	if err != nil {
		return nil, err
	}
	templates := make(map[string]string, len(pairs))
	for _, p := range pairs {
		templates[strings.TrimPrefix(p.key, "raoh.")] = p.value
	}
	return &Messages{templates: templates}, nil
}

// allText is an error naming a key or template of templates that is not
// UTF-8, as no sentence of an issue can be.
func allText(templates map[string]string) error {
	for k, t := range templates {
		if !isText(k) {
			return fmt.Errorf("raoh: the message key %q is not UTF-8", k)
		}
		if !isText(t) {
			return fmt.Errorf("raoh: the template of %s is not UTF-8", k)
		}
	}
	return nil
}

// FallingBackTo returns m with parent beneath its last layer, as a locale's
// file sits over its parent's.
func (m *Messages) FallingBackTo(parent *Messages) *Messages {
	if m.parent == nil {
		return &Messages{templates: m.templates, parent: parent}
	}
	return &Messages{templates: m.templates, parent: m.parent.FallingBackTo(parent)}
}

// WithOverrides returns a layer of overrides, keyed by message key or code,
// over m.
func (m *Messages) WithOverrides(overrides map[string]string) *Messages {
	if err := allText(overrides); err != nil {
		panic(err.Error())
	}
	return &Messages{templates: maps.Clone(overrides), parent: m}
}

// Template returns the template the most specific layer holding key has.
func (m *Messages) Template(key string) (string, bool) {
	for l := m; l != nil; l = l.parent {
		if t, ok := l.templates[key]; ok {
			return t, true
		}
	}
	return "", false
}

// Templates returns every key and the template the most specific layer
// holding it has.
func (m *Messages) Templates() map[string]string {
	out := map[string]string{}
	for l := m; l != nil; l = l.parent {
		for k, t := range l.templates {
			if _, ok := out[k]; !ok {
				out[k] = t
			}
		}
	}
	return out
}

// Resolve writes the sentence for i.
func (m *Messages) Resolve(i Issue) string {
	for l := m; l != nil; l = l.parent {
		for _, key := range []string{i.messageKey, i.code} {
			if t, ok := l.templates[key]; ok {
				if s, ok := InterpolateFully(t, i.meta); ok {
					return s
				}
			}
		}
	}
	return "validation failed: " + i.code
}

// Interpolate returns template with each {name} replaced by the value of the
// metadata entry name, written as [Issue] messages write it. A placeholder
// is "{" followed by a name and "}". A name starts with an ASCII letter or an
// underscore and goes on with ASCII letters, digits, underscores, dots and
// hyphens. A placeholder whose entry is missing is kept as written, and so
// is a brace that does not open a placeholder name. The template is read once:
// a value that holds "{other}" is not filled in turn.
func Interpolate(template string, meta map[string]any) string {
	s, _ := interpolate(template, meta, false)
	return s
}

// InterpolateFully is [Interpolate] that gives up when an entry is missing: it
// returns "" and false then.
func InterpolateFully(template string, meta map[string]any) (string, bool) {
	return interpolate(template, meta, true)
}

func interpolate(template string, meta map[string]any, strict bool) (string, bool) {
	var out strings.Builder
	rest := template
	for {
		open := strings.IndexByte(rest, '{')
		if open < 0 {
			break
		}
		out.WriteString(rest[:open])
		after := rest[open+1:]
		end := strings.IndexByte(after, '}')
		if end >= 0 && isPlaceholderName(after[:end]) {
			v, ok := meta[after[:end]]
			switch {
			case ok:
				out.WriteString(display(v))
			case strict:
				return "", false
			default:
				out.WriteString(rest[open : open+end+2])
			}
			rest = after[end+1:]
		} else {
			out.WriteByte('{')
			rest = after
		}
	}
	out.WriteString(rest)
	return out.String(), true
}

func isPlaceholderName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range []byte(name) {
		alpha := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
		if i == 0 && !alpha {
			return false
		}
		if !alpha && !(c >= '0' && c <= '9') && c != '.' && c != '-' {
			return false
		}
	}
	return true
}

// The most values one message writes of a metadata value, and how deep it goes
// into values held in values; past either, what is left is written "…".
const (
	messageFormValues = 1000
	messageFormDepth  = 16
)

// display writes a metadata value as Java's String.valueOf writes the value
// Raoh for Java holds: strings without quotes, lists as [a, b], maps as
// {k=v}, a float as Double.toString does, and a decimal as written.
//
// It calls no method of a type of the program's: what a String method gives
// is code, which could panic, never return, or say anything. This package's
// values and a time.Time are written as their own types write them; any other
// value by its kind, a named string as its text and a slice as a list; and a
// value whose kind holds nothing a message writes, a struct, a pointer, a
// func or a chan, as its type's name, <main.Point>.
//
// It writes what an issue holds, which holds no slice or map in itself
// (metadata.go). What it reads is bounded with what it writes: a slice is read
// to the last element written, and a map with more entries than are left to
// write is written {…} unread, since its entries are written in the order of
// their keys, which every key is read to find. Two keys are ordered by their
// values, not by how they are written, so two written alike are two entries
// still, in an order that does not depend on the map's.
func display(v any) string {
	f := messageForm{left: messageFormValues}
	return f.write(v)
}

type messageForm struct {
	left  int
	depth int
}

func (f *messageForm) write(v any) string {
	f.left--
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		return x
	case float64:
		return doubleToString(x)
	case float32:
		return floatToString(x)
	case json.Number:
		return string(x)
	case Decimal:
		return x.String()
	case bool:
		return strconv.FormatBool(x)
	case temporalValue:
		return x.String()
	case URI:
		return x.String()
	case UUID:
		return x.String()
	case time.Time:
		return x.String()
	}
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Bool:
		return strconv.FormatBool(rv.Bool())
	case reflect.String:
		return rv.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(rv.Int(), 10)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(rv.Uint(), 10)
	case reflect.Float32:
		return floatToString(float32(rv.Float()))
	case reflect.Float64:
		return doubleToString(rv.Float())
	case reflect.Slice, reflect.Array, reflect.Map:
		return f.held(rv)
	}
	return "<" + rv.Type().String() + ">"
}

// held writes a slice, an array or a map, and the values it holds.
func (f *messageForm) held(rv reflect.Value) string {
	if f.depth >= messageFormDepth {
		return "…"
	}
	f.depth++
	defer func() { f.depth-- }()
	var parts []string
	if rv.Kind() != reflect.Map {
		for i := range rv.Len() {
			if f.left <= 0 {
				parts = append(parts, "…")
				break
			}
			parts = append(parts, f.write(rv.Index(i).Interface()))
		}
		return "[" + strings.Join(parts, ", ") + "]"
	}
	if rv.Len() > f.left {
		return "{…}"
	}
	keys := rv.MapKeys()
	slices.SortFunc(keys, compareKeys)
	for _, k := range keys {
		if f.left <= 0 {
			parts = append(parts, "…")
			break
		}
		parts = append(parts, f.write(k.Interface())+"="+f.write(rv.MapIndex(k).Interface()))
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// compareKeys orders two keys of one map by their values, as fmt orders the
// keys of a map it prints: numbers, strings and booleans as themselves, arrays
// and structs by their elements and fields in turn, pointers and channels by
// address, and interfaces by the type, nil first, and then by the value. It
// calls no method of the keys.
func compareKeys(a, b reflect.Value) int {
	switch a.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return cmp.Compare(a.Int(), b.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return cmp.Compare(a.Uint(), b.Uint())
	case reflect.String:
		return cmp.Compare(a.String(), b.String())
	case reflect.Float32, reflect.Float64:
		return cmp.Compare(a.Float(), b.Float())
	case reflect.Complex64, reflect.Complex128:
		if c := cmp.Compare(real(a.Complex()), real(b.Complex())); c != 0 {
			return c
		}
		return cmp.Compare(imag(a.Complex()), imag(b.Complex()))
	case reflect.Bool:
		return cmp.Compare(boolRank(a.Bool()), boolRank(b.Bool()))
	case reflect.Pointer, reflect.UnsafePointer, reflect.Chan:
		return cmp.Compare(a.Pointer(), b.Pointer())
	case reflect.Array:
		for i := range a.Len() {
			if c := compareKeys(a.Index(i), b.Index(i)); c != 0 {
				return c
			}
		}
	case reflect.Struct:
		for i := range a.NumField() {
			if c := compareKeys(a.Field(i), b.Field(i)); c != 0 {
				return c
			}
		}
	case reflect.Interface:
		switch {
		case a.IsNil() || b.IsNil():
			return cmp.Compare(boolRank(!a.IsNil()), boolRank(!b.IsNil()))
		case a.Elem().Type() != b.Elem().Type():
			return cmp.Compare(a.Elem().Type().String(), b.Elem().Type().String())
		}
		return compareKeys(a.Elem(), b.Elem())
	}
	return 0
}

// boolRank is 1 for true and 0 for false.
func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}
