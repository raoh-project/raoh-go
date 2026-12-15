package raoh

import (
	"fmt"

	notation199x "github.com/raoh-project/notation-199x/go"
)

// An issue holds only text, sequences of Unicode scalar values, as JSON and
// every Raoh read them, and a Go string can hold any bytes. What a caller
// configures that an issue may come to say — a field name, a symbol, a literal,
// a tag, an allowed string, a prefix, a pattern, a message, a path segment, a
// template — is refused where it is given, with a panic as for any other
// configuration a decoder cannot be made with, and not where an input first
// makes an issue of it.

// requireText panics unless s is UTF-8, naming what s is.
func requireText(s, what string) string {
	if at := notation199x.InvalidUTF8At(s); at >= 0 {
		panic(fmt.Sprintf("raoh: %s is not UTF-8 at byte %d: %q", what, at, s))
	}
	return s
}

// requireTexts is requireText of each of ss.
func requireTexts(ss []string, what string) []string {
	for _, s := range ss {
		requireText(s, what)
	}
	return ss
}

// isText is whether s is UTF-8.
func isText(s string) bool {
	return notation199x.InvalidUTF8At(s) < 0
}
