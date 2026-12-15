# Changelog

The major and minor version are the version of the Raoh Specification the module follows, and the
patch part is the module's own. A section's heading is the version alone; the release on GitHub
gives its date.

## Unreleased

`Range` of an integer or decimal decoder panics when `min` is above `max`, as `Range` of a float
decoder and `Between` already did. `Range(10, 1)` built a decoder that refused every value, which the
Raoh Specification's `requires` conditions say is not a decoder. A decimal's bounds compare as
numbers, so `1.00` to `1.0` is in order. The conformance runner now holds raoh-go to every
`requires` entry of the pinned catalogue before it runs the cases: each condition, on each receiver,
has a probe that builds a form breaking it, which has to panic, and one meeting it at its edge,
which has to build. A condition the catalogue adds, moves or drops fails the run until a probe
follows it.

A run stops at the 129th `Lazy`. A recursive decoder took more of the goroutine's stack for each
level of nesting it read, so deep input, or a `Lazy` that reaches itself without reading any input,
ran until the stack ran out. A run now counts the `Lazy` decoders it is inside along the chain of
calls, and one that would enter the 129th stops without calling that `Lazy`'s function: `Decode`
returns an `*EvaluationLimitExceededError` with the limit and the path of the `Lazy`, as the Raoh
Specification's `evaluation.md` fixes for every implementation. The depth one field, element or
alternative reaches is not carried to the next. A stopped run is not an issue: `Fallback` does not
replace it, `OneOf` does not try the next alternative, and an object, list or dict decodes nothing
after it. The count travels with the `Path` a decoder is given, which `Equal`, `Segments` and
`String` ignore; an `Issue` and the error keep their path without it. A function that calls
`Decode` starts a run of its own, and recursion across such runs is not counted. The limit bounds
recursion through `Lazy`: it does not promise that every decoder fits on the stack.

How a Go value is read as input is public, for code that hands Go values on to another reader of
the input model and has to read them as the decoders do. `KindOf` gives a value's `Kind`, read
from `AsBool`, `AsString`, `AsNumber`, `AsArray`, `AsObject` and `AsBytes` and from nothing else,
and every decoder reads its input through these; `ActualOf` gives the `actual` of a
`type_mismatch`. A `Number` keeps the representation it was handed over in: `Text` for a
`json.Number`, `Integer` for an integer type, `Float` for a float with its width.

The kind was named separately before, and said `string` or `object` of values the decoders of
strings and objects refuse. A decoder now names them otherwise in `actual`:

- a string that is not UTF-8 is `non-UTF-8 string`, not `string`
- a nil `map[string]any` and a nil `*JSONObject` are `unknown`, not `object`
- a `map[string]any` with a key that is not UTF-8 is `map with a non-UTF-8 key`, not `object`: it
  is no object of the input model, whose member names are text, and a `Strict` used to report
  such a key as an unknown field, its bytes in the issue. `Strict` and `Object` refuse it as
  `type_mismatch` where they read members; neither reads it as having none, as they read what is
  no object, so it does not pass by an unknown field or a missing optional one
- a `json.Number` that holds no JSON number, such as `json.Number("NaN")`, `"0x10"` or `"+1"`, is
  `json.Number that is not a JSON number`, not `number`. It is a string nothing checked, and the
  decoders read its text as Go parses numbers: `Float64` gave NaN for `"NaN"`, which no JSON
  number is. A `float64` NaN or infinity stays a number

An issue holds only text, and a Go string can hold any bytes, which `encoding/json` writes with
U+FFFD in their place: an issue that held them was written as another. What a caller configures
that an issue may come to say is now refused with a panic where it is given, not where an input
first makes an issue of it: field names, known fields, enum names, the literal, variant tags and
the tag field, allowed strings, prefix, suffix, substring and pattern, messages, the code and
message of `Refine`, path segments, an issue's code, message key, message and metadata, and the
templates of `WithOverrides`, and the elements of `Contains` and `ContainsAll`, a named string or
an array holding one included. `ParseProperties` gives an error for a text that is not UTF-8 and
for a `\u` escape that leaves half a surrogate pair, which it wrote as U+FFFD. Package `encode`
refuses object keys, enum names, variant tags and the tag field that are not UTF-8. This covers the
text Raoh reads: a struct or a pointer in metadata, such as a `time.Time`, is the caller's and is
not read, and `encoding/json` writes it as its type says.

What an issue's metadata may hold is decided in one place, for a value a caller gives and for one
a decoder found in the input alike. A value is refused if it holds a string or map key that is not
UTF-8, a map whose keys are neither strings nor integers, nests deeper than 1000 (as a value that
holds itself does), or
holds more than 100000 values counted as its copy would hold them, so that a slice shared in many
places counts in each and a value of a few dozen slices cannot copy into a billion. Each is counted
from the value under its key: what `WithMeta` takes, `Meta` and `Render` give back, where `Meta`
used to count the map of all the metadata as a level and panic on a value `WithMeta` took. A value
a caller gives is refused with a panic; one a decoder found is named in words in its place, and
the issue is made all the same: the duplicates of a `Unique` or `UniqueBy` list hold
`non-UTF-8 string`, `value nested deeper than N`, `value holding more than N values`,
`map whose keys are no strings or integers` or `map whose keys have exported methods` in place of
such an element, where these used to panic or run without end. The list is held whole where it
can be; otherwise each element is read by itself, one level down and with an equal share of the
100000 values, and N is the bound it was read with. Whether an element is held depends on it
alone; which words name one refused for more than one reason may depend on the order a map gives
its entries in; past 100000 duplicates, the list keeps the first 99999 and ends with
`and N more`, so `duplicates` is a list whatever it holds. `Interpolate` and `InterpolateFully`
take each value they write as `WithMeta` does, and panic where it would.

This breaks code that put a map with keys of another type in metadata, such as a `map[float64]T`,
a `map[bool]T`, or a map keyed by a struct or by a type with exported methods, such as a
`MarshalText`, harmless ones included: `WithMeta` panics on it now. Such a key reads as text only by a conversion of the program's, which an issue does not
run; and a float key may be NaN, which equals no key, itself included. Convert the keys to strings
before putting the map in an issue.

A message writes a metadata value by what it holds and calls none of its methods. It used to call
the `String` method of a type of the program's, which could panic or say anything; now a named
string is written as its text, and a struct or a pointer of the program's as its type's name,
`<main.Point>`. This package's values and a `time.Time` are written as before. A slice or map
that holds itself used to recurse until the stack ran out, which no `recover` reaches; no issue
holds one now. A message goes 16 deep and writes at most 1000 values, and writes `…` past either.
The 1000 are counted where each value is written, a map's keys and values included, and a map
with more entries than are left to write is written `{…}` without reading its keys. The entries
of a map are read as the map gives them, key and value together, and ordered by their keys, which
are strings or integers and so all unequal: a NaN key no longer makes a message panic.

`KindOf` tells an object by its keys without sorting them or making a `JSONObject`. The
`JSONObject` that `AsObject` makes of a map holds the members of the map at that moment in a map
of its own, so a member added to the map later is neither among its names nor among its members.

An issue written for a log, by `Issue.String` and `Issues.Error`, and the path in the message of
an `EvaluationLimitExceededError` follow the Raoh Specification's "Issues in a log", so every
implementation writes the same line. A path's text and a message's text escape a backslash as
`\\`; a tab, line feed and carriage return as `\t`, `\n` and `\r`; every other C0 and C1 control,
U+2028, U+2029 and the controls of the Unicode Bidirectional Algorithm (U+061C, U+200E, U+200F,
U+202A to U+202E, U+2066 to U+2069) as `\u{hex}`, such as `\u{0}` and `\u{202e}`; and, in a
path's text, a colon as `\u{3a}`, so the first colon of a line ends the path. Every other character
is written as it is. The escapes keep the logical text, the characters a program reads from the
line, not what a viewer shows: the characters of the Unicode property Bidi_Control are escaped so
that the input cannot embed, override or isolate a direction or place a directional mark, and every
other character keeps its own direction, so a viewer still orders right-to-left letters, and a
character that shows nothing such as U+3164, by their own. These escapes used to be Go's, `\x00` and `\u2028`, for every character that
is not graphic, a set that grew with the version of Unicode Go has.

The `candidates` of a `one_of_failed` are an entry of its metadata like any other, and the message
reads the same entries `Meta` and `Render` give. A template's `{candidates}` writes
`<issues of n candidates>`, as Raoh for Java does, and no message of the issues they hold, so that a
message of nested `OneOf`s takes time in the issues and not in two to the power of their depth; it
used to find no entry, so a catalogue passed the template over. `WithMeta("candidates", x)` on a
`one_of_failed` replaces the candidates: `Meta`, `Render` and the message all give `x`, where
`Meta` and `Render` used to give the candidates and only the message `x`, as Raoh for Java, PHP and
TypeScript do.

`Contains`, `ContainsAll`, `Unique` and `UniqueBy` compare elements as the Raoh Specification's
value model compares values, as the catalogue says they do, and package `encode`'s `EnumOf` finds
a value's name so too. They used Go's `==`, which holds -0 and +0 equal and a NaN unequal to every
NaN, so `Unique` reported `[0, -0]` as a duplicate and passed two NaNs, and `Contains(-0)` passed
`[0]`. It also compares a `time.Time` by its `*time.Location`. An offset date-time is read into
`time.FixedZone("", offset)`, which gives one shared location only for whole hours from -12 to
+14, so two offset date-times read from the same text at `+05:30` were not the same; `Z` is read
as `time.UTC`, so `…Z` and `…+00:00` were not the same either; and a `Contains` of a time in a zone
of the program's found none. Now -0 and +0 are two values, every NaN is one, and a `time.Time` is
the same as another with the same instant and offset. A type defined from `float32`, `float64` or
`time.Time`, such as `type Celsius float64`, is compared as that type is. Every other type, a
struct, array or complex number among them, is still compared with `==`, even when it holds a
float or a time. `ToSet` still gives a Go map, which compares its keys with `==`, as the
divergence R001012 declares.

## 0.9.0

The first release. The decoders follow the Raoh Specification 0.9, and `scripts/conformance.sh`
checks them against every case of its suite: encode, messages-en and messages-ja are conformant,
and core is conformant but for one case declared a divergence, R001012. `ToSet` gives a Go map,
which holds `-0.0` and `0.0` of a list of floats as one element where the specification holds two.

The text rules come from notation-199x 0.2.0: White_Space, lengths in Unicode scalar values, case
conversion, normalization, the temporal grammar and the pattern language follow Unicode 18.0.0
whatever the Go release.

A module required at a commit before this release reads some input differently:

- `Pattern` takes the pattern language of the specification instead of the syntax of `regexp`.
- A string holding bytes that are not UTF-8 is `type_mismatch`.
- `Email` accepts the specification's ASCII profile of RFC 5321's `Mailbox`. A ULID takes either
  case and refuses a value past 128 bits. `URI` and `URL` accept the whole RFC 3986 production.
- Offset date-times compare by the instant. A float is rounded once, and `-0` stays -0.
- `Default` gives the default for a null or missing input, looked at before the decoder runs.
- Each field of an `Object` checks for itself that the input is an object, and a strict object
  nested in another reports an unknown member once.
- Floats in messages are written by Java's two-digit rule (`4.9E-324`).
- `invalid_format.json` is no longer in the shared message catalogue.

And in the API:

- `EnumOf` and `Literal` take `.Message`.
- `encode.Entry` owns one key, and `encode.Object` refuses a key given twice.
- `DiscriminateBy` is added.
