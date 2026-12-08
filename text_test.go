package raoh_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/raoh-project/raoh-go"
	"github.com/raoh-project/raoh-go/encode"
)

// An issue holds only text, and a Go string can hold any bytes. What a caller
// configures is refused where it is given; what an input or a decoder's
// function gives is named in words that are text; and every issue is written as
// JSON that says what it holds.

const notText = "a\xffb"

type label string

func asLabel(s string) label { return label(s) }

func asPair(s string) [2]label { return [2]label{label(s), label(s)} }

func TestWhatACallerConfiguresIsRefusedWhereItIsGivenUnlessItIsText(t *testing.T) {
	d := raoh.Int()
	for what, make := range map[string]func(){
		"a field name":       func() { raoh.Object(raoh.Fields().Field(notText, d)) },
		"a known field":      func() { raoh.Strict(d, notText) },
		"an enum name":       func() { raoh.EnumOf(map[string]int{notText: 1}) },
		"the literal":        func() { raoh.Literal(notText) },
		"a variant tag":      func() { raoh.Variant(notText, d) },
		"a tag in a map":     func() { raoh.DiscriminateWith("k", raoh.String(), map[string]raoh.DecoderOf[int]{notText: d}) },
		"the tag field":      func() { raoh.Discriminate(notText, raoh.Variant("a", d)) },
		"an allowed string":  func() { raoh.String().OneOf(notText) },
		"the prefix":         func() { raoh.String().StartsWith(notText) },
		"the suffix":         func() { raoh.String().EndsWith(notText) },
		"the substring":      func() { raoh.String().Contains(notText) },
		"the pattern":        func() { raoh.String().Pattern(notText) },
		"a required element": func() { raoh.List(raoh.String()).Contains(notText) },
		"a named element":    func() { raoh.List(raoh.String().Map(asLabel)).ContainsAll("a", notText) },
		"an element's text":  func() { raoh.List(raoh.String().Map(asPair)).ContainsAll([2]label{"a", notText}) },
		"a message":          func() { raoh.String().NonBlank().Message(notText) },
		"a choice message":   func() { raoh.Literal("a").Message(notText) },
		"a refine code":      func() { d.Refine(func(int) bool { return true }, notText, "m") },
		"a path segment":     func() { raoh.PathOf(notText) },
		"an issue's code":    func() { raoh.NewIssue(notText) },
		"an issue's key":     func() { raoh.NewIssue("c").WithMessageKey(notText) },
		"an issue's message": func() { raoh.NewIssue("c").WithMessage(notText) },
		"a metadata key":     func() { raoh.NewIssue("c").WithMeta(notText, 1) },
		"a metadata string":  func() { raoh.NewIssue("c").WithMeta("v", []any{notText}) },
		"a metadata map key": func() { raoh.NewIssue("c").WithMeta("v", map[string]int{notText: 1}) },
		"a template":         func() { raoh.English.WithOverrides(map[string]string{"required": notText}) },
		"an encoded key":     func() { encode.Object(encode.Property(notText, func(int) int { return 0 }, encode.Int())) },
		"an encoded name":    func() { encode.EnumOf(map[string]int{notText: 1}) },
	} {
		if !panics(make) {
			t.Errorf("%s: not refused", what)
		}
	}
	for _, text := range []string{"raoh.required=" + notText, `raoh.required=\uD800`, `raoh.required=\uDC00\uD800`} {
		if _, err := raoh.ParseProperties(text); err == nil {
			t.Errorf("%q: a catalogue whose template is not text, and no error", text)
		}
	}
	if m, err := raoh.ParseProperties(`raoh.required=😀`); err != nil {
		t.Errorf("a surrogate pair: %v", err)
	} else if got, _ := m.Template("required"); got != "😀" {
		t.Errorf("a surrogate pair: %q", got)
	}
}

func TestAnIssueAboutWhatIsNoTextIsWrittenAsText(t *testing.T) {
	_, mapKey := raoh.Strict(raoh.Int(), "a").Decode(map[string]any{"a": 1, notText: 2})
	_, duplicates := raoh.List(raoh.Int().Map(func(int) label { return label(notText) })).Unique().Decode([]any{1, 2})
	for name, c := range map[string]struct {
		err  error
		says string
	}{
		"a map with a key that is not UTF-8":            {mapKey, "map with a non-UTF-8 key"},
		"duplicates a function made that are not UTF-8": {duplicates, "non-UTF-8 string"},
	} {
		var issues *raoh.Issues
		if !errors.As(c.err, &issues) {
			t.Fatalf("%s: %v", name, c.err)
		}
		// encoding/json writes a string that is not UTF-8 with U+FFFD in place
		// of its bytes: an issue that held one would be written as another.
		written, err := json.Marshal(issues.Render(raoh.English))
		if err != nil || !utf8.Valid(written) || strings.Contains(string(written), "�") {
			t.Fatalf("%s: %s %v", name, written, err)
		}
		if !strings.Contains(string(written), c.says) {
			t.Errorf("%s: %s, want it to say %q", name, written, c.says)
		}
	}
}
