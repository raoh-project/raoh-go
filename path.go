package raoh

import (
	"strconv"
	"strings"
)

// Path is where in the input a value was found. The zero value is the root.
//
// A path is a sequence of segments, each written as text: a member name, or
// an index in decimal. [Path.Index] takes an int for convenience; the segment
// it makes is the same as [Path.Key] with the decimal digits.
//
// A Path is not comparable with ==, which would compare where the paths are
// stored and not what they say. Use [Path.Equal].
//
// The path a decoder hands to a function of the caller's, as
// [NewDecoderWithPath] does, also carries how many [Lazy] decoders the run is
// inside along the chain of calls that reached it. That count is state of the
// run, not part of the location: Equal, Segments and String ignore it, and an
// [Issue] or an [EvaluationLimitExceededError] keeps its path without it. A
// path made from one with Key, Index or Append keeps its count; a path made
// with [PathOf] or as the zero value is part of no run.
type Path struct {
	_    [0]func()
	node *pathNode
	// lazyDepth is how many Lazy decoders the run is inside. It is held here
	// and not in a node, so entering a Lazy makes no node and a node shared by
	// two paths holds the state of neither run.
	lazyDepth int
}

// lazyDepthLimit is the deepest a run goes into Lazy decoders.
const lazyDepthLimit = 128

type pathNode struct {
	parent  *pathNode
	key     string
	index   int
	isIndex bool
}

// Key returns the path of the member name below p. It panics when name is not
// UTF-8, which no member name of the input model is.
func (p Path) Key(name string) Path {
	return p.key(requireText(name, "a path segment"))
}

// key is Key of a name already known to be UTF-8: one the input or a decoder's
// configuration holds.
func (p Path) key(name string) Path {
	return Path{node: &pathNode{parent: p.node, key: name}, lazyDepth: p.lazyDepth}
}

// Index returns the path of the element at i below p.
func (p Path) Index(i int) Path {
	return Path{node: &pathNode{parent: p.node, index: i, isIndex: true}, lazyDepth: p.lazyDepth}
}

// enterLazy returns the path a Lazy decoder hands the decoder it supplies:
// the same location, one Lazy deeper in the run. A run already as deep as it
// goes stops, and enterLazy returns the stop in place of a path.
func (p Path) enterLazy() (Path, *EvaluationLimitExceededError) {
	if p.lazyDepth >= lazyDepthLimit {
		return Path{}, &EvaluationLimitExceededError{limit: lazyDepthLimit, at: p.node}
	}
	p.lazyDepth++
	return p, nil
}

// PathOf returns the path of the members named by segments, from the root
// down. With none it is the root. Each segment is taken as text, so
// PathOf("items", "0") equals the path of [Path.Index](0) below "items".
func PathOf(segments ...string) Path {
	var p Path
	for _, s := range segments {
		p = p.Key(s)
	}
	return p
}

// Equal reports whether p and other are the same sequence of segments, as
// [Path.Segments] and [Path.String] read them: the member "0" and the element
// at index 0 are the same segment.
func (p Path) Equal(other Path) bool {
	a, b := p.node, other.node
	for a != nil && b != nil {
		if a == b {
			return true
		}
		if !sameSegment(a, b) {
			return false
		}
		a, b = a.parent, b.parent
	}
	return a == b
}

func sameSegment(a, b *pathNode) bool {
	switch {
	case a.isIndex && b.isIndex:
		return a.index == b.index
	case !a.isIndex && !b.isIndex:
		return a.key == b.key
	case a.isIndex:
		return strconv.Itoa(a.index) == b.key
	default:
		return a.key == strconv.Itoa(b.index)
	}
}

// IsRoot reports whether p is the root of the input.
func (p Path) IsRoot() bool { return p.node == nil }

// Segments returns the keys and indexes of p from the root down, indexes
// written in decimal.
func (p Path) Segments() []string {
	var segs []string
	for n := p.node; n != nil; n = n.parent {
		if n.isIndex {
			segs = append(segs, strconv.Itoa(n.index))
		} else {
			segs = append(segs, n.key)
		}
	}
	for i, j := 0, len(segs)-1; i < j; i, j = i+1, j-1 {
		segs[i], segs[j] = segs[j], segs[i]
	}
	return segs
}

// pointerEscape writes a segment of a JSON Pointer: ~ as ~0 and / as ~1.
var pointerEscape = strings.NewReplacer("~", "~0", "/", "~1")

// String returns p as a JSON Pointer (RFC 6901). The root is "". A member name
// is written as the input has it, newlines included.
func (p Path) String() string {
	var b strings.Builder
	for _, s := range p.Segments() {
		b.WriteByte('/')
		if strings.ContainsAny(s, "~/") {
			pointerEscape.WriteString(&b, s)
		} else {
			b.WriteString(s)
		}
	}
	return b.String()
}

// logText is p for a line of a log: root at the root, and elsewhere String
// with the escapes escapeForLog writes in a path's text, a colon among them,
// so that no member name can make one line read as two or move the colon that
// ends the path. Every text of this package that names a path for a person
// writes it with logText.
func (p Path) logText(root string) string {
	if p.IsRoot() {
		return root
	}
	return escapeForLog(p.String(), true)
}

// Append returns other below p: the path that reads other as relative to p.
// It is part of the run p is part of; the run of other is not kept.
func (p Path) Append(other Path) Path {
	if p.IsRoot() {
		return Path{node: other.node, lazyDepth: p.lazyDepth}
	}
	if other.IsRoot() {
		return p
	}
	var nodes []*pathNode
	for n := other.node; n != nil; n = n.parent {
		nodes = append(nodes, n)
	}
	out := p
	for i := len(nodes) - 1; i >= 0; i-- {
		if n := nodes[i]; n.isIndex {
			out = out.Index(n.index)
		} else {
			out = out.key(n.key)
		}
	}
	return out
}
