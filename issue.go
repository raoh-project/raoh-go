package raoh

import (
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// Issue is one problem found in the input: where it is, what kind it is, and
// what else its code says.
//
// An issue carries no sentence of its own. Its code, message key and meta are
// what a program reads; the sentence a person reads is written from them by a
// [Resolver] such as [English] or [Japanese]. A message given with
// [Issue.WithMessage] replaces that sentence in every language.
//
// An issue's metadata is one map of entries, and every reader of it reads that
// map: [Issue.Meta], [Issues.Render] and the {name} placeholders of a message.
// The candidates of a one_of_failed are one entry of it, held as issues and
// written when the metadata is read, and [Issue.WithMeta] replaces them as it
// replaces any entry.
type Issue struct {
	// at is where the issue is, without the state of the run the path it was
	// given carried, so an issue carries nothing of one run into another.
	at            *pathNode
	code          string
	messageKey    string
	meta          map[string]any
	customMessage string
	hasCustom     bool
	// byStrict is whether a Strict, or the Strict of an Object, made this
	// unknown_field in the decode that is running, so that a Strict around it
	// does not report the member again. It lives as long as that decode: an
	// issue crosses into the caller's hands, and back, only through
	// Issues.published, which drops it, so an issue a caller holds or returns
	// never has it.
	byStrict bool
}

// candidates is what each alternative of a OneOf reported, as a one_of_failed
// holds it in its metadata: kept as issues, so that they are written in the
// language the metadata is read in and move with the issue that holds them.
// Only OneOf makes one, and only metaIn and heldEntry read it.
type candidates []candidate

// candidate is the issues one alternative of a OneOf reported, and its place
// among them.
type candidate struct {
	index  int
	issues Issues
}

// written is cs as the metadata of the issue that holds them reads, with their
// messages written by r: [{"candidate": index, "issues": [...]}], each issue
// in the form Render gives it.
func (cs candidates) written(r Resolver) []any {
	out := make([]any, len(cs))
	for n, c := range cs {
		issues := make([]any, c.issues.Len())
		for k, ri := range c.issues.Render(r) {
			issues[k] = map[string]any{"path": ri.Path, "code": ri.Code, "message": ri.Message, "meta": ri.Meta}
		}
		out[n] = map[string]any{"candidate": c.index, "issues": issues}
	}
	return out
}

// rebased is cs with each path read as relative to prefix.
func (cs candidates) rebased(prefix Path) candidates {
	out := make(candidates, len(cs))
	for n, c := range cs {
		out[n] = candidate{c.index, c.issues.Rebase(prefix)}
	}
	return out
}

// NewIssue returns an issue with code at the root, with the code as its
// message key. Returned from a function given to AndThen, it is moved to the
// path the decoder is at.
//
// An issue holds only text where it reads text: NewIssue, WithMessageKey,
// WithMessage and WithMeta panic on a string that is not UTF-8. A struct or a
// pointer in metadata is the caller's, and the text in it is not read, as
// WithMeta says.
func NewIssue(code string) Issue {
	requireText(code, "an issue's code")
	return Issue{code: code, messageKey: code}
}

// WithMessageKey returns i with key naming the check that produced it.
func (i Issue) WithMessageKey(key string) Issue {
	i.messageKey = requireText(key, "an issue's message key")
	return i
}

// WithMeta returns i with one more entry of metadata.
//
// Metadata is a tree of values like JSON's: scalars, and slices, arrays, maps
// and interfaces holding more of them, a map's keys being strings or integers
// of a type with no exported methods, which read as text with no conversion of the
// program's. The issue owns that
// tree: WithMeta copies
// every slice, array and map in value, at any depth, so changing them
// afterwards does not change the issue, and Meta hands out copies of its own.
// A struct or a pointer in the tree, such as a time.Time, is a value of the
// caller's, held as it was given: the issue copies a struct as Go assigns it,
// does not copy what a pointer or a struct's fields refer to, and reads
// nothing in either, the text in it included. WithMeta panics where value holds
// a string or a map key that is not UTF-8 or a map with keys of another kind
// or of a type with exported methods, nests deeper than 1000 counted from value, as a slice or map that holds
// itself does without end, or holds more than 100000 values in all, counted
// as the copy would hold them, so that one slice held in many places counts
// in each. What it takes, Meta and Render give back.
//
// A message writes each value by what it holds and calls none of its
// methods: a value of the program's type whose kind holds nothing a message
// writes, a struct or a pointer, is written as its type's name.
func (i Issue) WithMeta(key string, value any) Issue {
	return i.withHeld(requireText(key, "a metadata key"), metaValue(value))
}

// entriesIn gives the entries of i's metadata by name, as a message reads them,
// the candidates of a one_of_failed written by r.
func (i Issue) entriesIn(r Resolver) func(string) (held, bool) {
	return func(name string) (held, bool) {
		v, ok := i.meta[name]
		if !ok {
			return held{}, false
		}
		e, _ := readEntry(v, r)
		return held{e}, true
	}
}

// readEntry is v, a value under a key of an issue's metadata, as every reader
// of the metadata reads it: the candidates of a one_of_failed written by r,
// made for this read, and any other value as the issue holds it, which fresh
// says is not so: a reader that hands it out copies it.
func readEntry(v any, r Resolver) (value any, fresh bool) {
	if cs, ok := v.(candidates); ok {
		return cs.written(r), true
	}
	return v, false
}

// withHeld returns i with h under key, as it is.
func (i Issue) withHeld(key string, h held) Issue {
	m := maps.Clone(i.meta)
	if m == nil {
		m = map[string]any{}
	}
	m[key] = h.value
	i.meta = m
	return i
}

// withMetaMap returns i with meta as its metadata, in place of what it had,
// each value taken as WithMeta takes it. It copies the map once, where a
// WithMeta per entry would copy the whole map each time.
func (i Issue) withMetaMap(meta map[string]any) Issue {
	i.meta = heldMeta(meta)
	return i
}

// heldMeta is a copy of meta as an issue holds it: each key text, and each value
// as WithMeta takes it, its depth counted from the value. What an issue holds
// it copies again as it is, since it took each value once already.
func heldMeta(meta map[string]any) map[string]any {
	if meta == nil {
		return nil
	}
	out := make(map[string]any, len(meta))
	for k, v := range meta {
		out[requireText(k, "a metadata key")] = metaValue(v).value
	}
	return out
}

// WithMessage returns i with message as its sentence in every language, in
// place of the catalogue's.
func (i Issue) WithMessage(message string) Issue {
	i.customMessage = requireText(message, "an issue's message")
	i.hasCustom = true
	return i
}

// At returns i at path p. The issue keeps where p is, and not the state of
// the run p was given in.
func (i Issue) At(p Path) Issue {
	i.at = p.node
	return i
}

// Rebase returns i with its path read as relative to prefix. The issues of a
// one_of_failed's candidates are of the same input, and move with it. Only
// where prefix is is kept, as At keeps it.
func (i Issue) Rebase(prefix Path) Issue {
	i.at = prefix.Append(i.Path()).node
	for k, v := range i.meta {
		if cs, ok := v.(candidates); ok {
			i = i.withHeld(k, held{cs.rebased(prefix)})
		}
	}
	return i
}

// Path returns where in the input the problem is.
func (i Issue) Path() Path { return Path{node: i.at} }

// Code returns what kind of problem it is: one of the Code constants or a
// caller's own.
func (i Issue) Code() string { return i.code }

// MessageKey returns the key a catalogue looks up first: the code, or a
// refinement of it such as out_of_range.minimum.
func (i Issue) MessageKey() string { return i.messageKey }

// Meta returns a copy of what else the code says about the problem, such as
// the bound a value fell outside of. Its slices, arrays and maps are copies
// too, at any depth, so changing them changes neither the issue nor the
// decoder that made it; a struct or a pointer is as [Issue.WithMeta] says.
// The candidates of a one_of_failed are written with English messages; Render
// writes them in the language it is given.
func (i Issue) Meta() map[string]any { return i.metaIn(English) }

// metaIn is Meta with the candidates of a one_of_failed written by r: each
// entry as readEntry reads it, and a copy of what the issue holds.
func (i Issue) metaIn(r Resolver) map[string]any {
	m := make(map[string]any, len(i.meta))
	for k, v := range i.meta {
		e, fresh := readEntry(v, r)
		if !fresh {
			e = metaValue(e).value
		}
		m[k] = e
	}
	return m
}

// CustomMessage returns the message given with [Issue.WithMessage], if there
// is one.
func (i Issue) CustomMessage() (string, bool) { return i.customMessage, i.hasCustom }

// Message returns the sentence a person reads: the custom message if there is
// one, or what r writes.
func (i Issue) Message(r Resolver) string {
	if i.hasCustom {
		return i.customMessage
	}
	return r.Resolve(i)
}

// String returns the issue as one line of a log, as the Raoh Specification's
// "Issues in a log" writes it: the text of its path, ": ", and the text of
// its English message. The path's text is "(root)" for the root and the JSON
// Pointer elsewhere. Both texts can hold text from the input, such as the name
// of an unknown member, and are written with the escapes of escapeForLog, so
// no input makes the line read as two or moves the colon that ends the path.
// The escapes keep the logical text, the characters a program reads from the
// line, not what a viewer shows: a viewer still orders right-to-left letters
// by their own direction.
func (i Issue) String() string {
	return i.Path().logText("(root)") + ": " + escapeForLog(i.Message(English), false)
}

// escapeForLog writes s for a line of a log. A backslash is written as two;
// a tab, line feed and carriage return as \t, \n and \r; every other C0 and
// C1 control, U+2028, U+2029 and the characters of the Unicode property
// Bidi_Control, so that the input cannot embed, override or isolate a
// direction or place a directional mark, as \u{hex} of the code point,
// lowercase and without leading zeros; and, in a path's text, a colon as
// \u{3a}. Every other character is written as it is, and keeps its own
// direction whether it is seen or not: the list is fixed and does not follow
// the version of Unicode.
func escapeForLog(s string, path bool) string {
	if !strings.ContainsFunc(s, func(r rune) bool { return escapedInLog(r, path) }) {
		return s
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\\':
			b.WriteString(`\\`)
		case r == '\t':
			b.WriteString(`\t`)
		case r == '\n':
			b.WriteString(`\n`)
		case r == '\r':
			b.WriteString(`\r`)
		case escapedInLog(r, path):
			b.WriteString(`\u{`)
			b.WriteString(strconv.FormatInt(int64(r), 16))
			b.WriteByte('}')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// escapedInLog reports whether escapeForLog writes r as an escape.
func escapedInLog(r rune, path bool) bool {
	switch {
	case r == '\\', r <= 0x1f, 0x7f <= r && r <= 0x9f:
		return true
	case r == 0x2028, r == 0x2029:
		return true
	case r == 0x061c, r == 0x200e, r == 0x200f, 0x202a <= r && r <= 0x202e, 0x2066 <= r && r <= 0x2069:
		return true
	case r == ':':
		return path
	}
	return false
}

// Issues is every problem a decode found, in the order it found them. A
// non-empty *Issues is the error Decode returns for invalid input. The zero
// value is empty.
type Issues struct {
	items []Issue
	// claimed is how much of the array under items has been taken, shared by
	// every Issues whose items lie in that array, or nil where none of it is
	// known to be free. See extended.
	claimed *atomic.Int64
}

// Invalid returns issues as an error. Returned from a function given to
// AndThen, it reports the input as invalid, so its issues are gathered with
// those of the other fields; they are read as relative to the path the decoder
// is at. Any other error a function returns stops the decode.
func Invalid(issues ...Issue) error {
	is := Issues{items: slices.Clone(issues)}.published()
	return &is
}

// published is is as a caller sees it, without the marks a decode keeps for
// itself while it runs. Every issue that leaves a decode for the caller, from
// Decode or to the function given to FallbackFunc, and every issue that comes
// back from a caller's function or Invalid, goes through it. It copies only a
// list that holds a mark.
func (is Issues) published() Issues {
	n := slices.IndexFunc(is.items, func(i Issue) bool { return i.byStrict })
	if n < 0 {
		return is
	}
	out := slices.Clone(is.items)
	for k := n; k < len(out); k++ {
		out[k].byStrict = false
	}
	return Issues{items: out}
}

// unknownMember is the unknown_field a Strict reports for the member k at p.
func unknownMember(k string, p Path) Issue {
	i := NewIssue(CodeUnknownField).WithMeta("field", k).At(p)
	i.byStrict = true
	return i
}

// Len returns the number of issues.
func (is Issues) Len() int { return len(is.items) }

// All returns a copy of the issues in the order they were found.
func (is Issues) All() []Issue { return slices.Clone(is.items) }

// Error writes each issue as [Issue.String] does, a line each, in their
// order, separated by a line feed.
func (is *Issues) Error() string {
	lines := make([]string, len(is.items))
	for n, i := range is.items {
		lines[n] = i.String()
	}
	return strings.Join(lines, "\n")
}

// RenderedIssue is an issue with its message written, in the form Raoh for
// Java and PHP give an issue as JSON.
//
// Its fields can hold text from the input. Path names the members the input
// has, such as an unknown member; Meta holds values the input gave, such as
// actual, the duplicates of a list or the name of an unknown member, and what a
// caller put there with WithMeta; and Message is filled from Meta. Write them
// to a response only where showing the input back to its sender is intended,
// and filter or omit Meta otherwise.
type RenderedIssue struct {
	Path    string         `json:"path"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Meta    map[string]any `json:"meta"`
}

// Render returns the issues with their messages written by r, ready to be
// written out as JSON: [{"path", "code", "message", "meta"}, ...]. See
// [RenderedIssue] for what in them can come from the input.
func (is Issues) Render(r Resolver) []RenderedIssue {
	out := make([]RenderedIssue, len(is.items))
	for n, i := range is.items {
		out[n] = RenderedIssue{i.Path().String(), i.code, i.Message(r), i.metaIn(r)}
	}
	return out
}

// Flatten returns the messages r writes, grouped by the JSON Pointer of their
// path.
func (is Issues) Flatten(r Resolver) map[string][]string {
	out := map[string][]string{}
	for _, i := range is.items {
		p := i.Path().String()
		out[p] = append(out[p], i.Message(r))
	}
	return out
}

// Format returns the messages r writes as a tree following the paths, in the
// form of Raoh for Java's Issues.format: each member, and each index written
// in decimal, is a map, and the messages at a path are the list under its
// "_errors" key. Messages at the root are under "_errors" of the result.
//
// The tree cannot tell an input member named "_errors" from the list of
// messages, so it is a projection for showing, not a form to read the issues
// back from; use [Issues.All], [Issues.Render] or [Issues.GroupByPath] for
// that. The messages can hold text from the input; see [RenderedIssue].
func (is Issues) Format(r Resolver) map[string]any {
	root := map[string]any{}
	for _, i := range is.items {
		node := root
		for _, seg := range i.Path().Segments() {
			next, ok := node[seg].(map[string]any)
			if !ok {
				next = map[string]any{}
				node[seg] = next
			}
			node = next
		}
		msgs, _ := node["_errors"].([]string)
		node["_errors"] = append(msgs, i.Message(r))
	}
	return root
}

// GroupByPath returns the issues grouped by the JSON Pointer of their path,
// each group in the order its issues were found.
func (is Issues) GroupByPath() map[string]Issues {
	out := map[string]Issues{}
	for _, i := range is.items {
		p := i.Path().String()
		g := out[p]
		g.appendInPlace(i)
		out[p] = g
	}
	return out
}

// Add returns the issues followed by more, leaving is as it was. Adding to
// the most recent result of an Add or Merge takes time in the issues added, so
// a loop that adds one issue at a time takes time linear in the issues.
func (is Issues) Add(more ...Issue) Issues { return is.extended(more) }

// Merge returns the issues followed by those of other, leaving both as they
// were. It takes time in the issues of other where is is the most recent
// result of an Add or Merge, as Add does.
func (is Issues) Merge(other Issues) Issues { return is.extended(other.items) }

// extended is the issues followed by more, and the one way a list of issues
// grows.
//
// A list is never changed: what extended gives is another list. To keep a loop
// of additions linear it writes more into the room after is in the same array
// where that room is free, and the room is free only to the first list to claim
// it: claimed counts what of the array has been taken, and a list that is not
// the longest taken from it copies instead. So two lists made from one hold
// what each was given, and is is never changed under whoever holds it.
func (is Issues) extended(more []Issue) Issues {
	if len(more) == 0 {
		return is
	}
	n := len(is.items)
	if is.claimed != nil && cap(is.items)-n >= len(more) &&
		is.claimed.CompareAndSwap(int64(n), int64(n+len(more))) {
		items := is.items[:n+len(more)]
		copy(items[n:], more)
		return Issues{items, is.claimed}
	}
	// A copy, grown as append grows a slice, into an array no other list has.
	items := append(slices.Clip(is.items), more...)
	claimed := new(atomic.Int64)
	claimed.Store(int64(len(items)))
	return Issues{items, claimed}
}

// Rebase returns the issues with each path read as relative to prefix.
func (is Issues) Rebase(prefix Path) Issues {
	out := make([]Issue, len(is.items))
	for n, i := range is.items {
		out[n] = i.Rebase(prefix)
	}
	return Issues{items: out}
}

func (is *Issues) appendInPlace(i ...Issue) { *is = is.extended(i) }

// asIssues reports whether err is made of Raoh issues only. A single wrapper
// such as fmt.Errorf("...: %w", issues) is looked through, and a join counts
// only when every branch is made of issues, so an ordinary error in the same
// tree is never mistaken for invalid input.
func asIssues(err error) (Issues, bool) {
	switch e := err.(type) {
	case nil:
		return Issues{}, false
	case *Issues:
		if e == nil || e.Len() == 0 {
			return Issues{}, false
		}
		return *e, true
	case interface{ Unwrap() []error }:
		var all Issues
		for _, b := range e.Unwrap() {
			is, ok := asIssues(b)
			if !ok {
				return Issues{}, false
			}
			all.appendInPlace(is.items...)
		}
		return all, all.Len() > 0
	}
	if inner := errors.Unwrap(err); inner != nil {
		return asIssues(inner)
	}
	return Issues{}, false
}
