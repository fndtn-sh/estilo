package estilo_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/fndtn-sh/estilo"
)

func parse(source string) *estilo.Sheet {
	return estilo.Parse(source, nil)
}

func lastNode(sheet *estilo.Sheet) *estilo.Node {
	var last *estilo.Node
	for node := range sheet.All() {
		last = node
	}

	return last
}

func TestNormalizedDropsCommentsAndCollapsesWhitespace(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{"runs of whitespace", "a  b\n\t c", "a b c"},
		{"whitespace at both ends", " \n x y \t ", "x y"},
		{"comment between spaces", "a /* c */ b", "a b"},
		{"comment between tokens", "a/**/b", "ab"},
		{"unclosed comment", "a /* b", "a"},
		{"newlines of every kind", "a\r\nb\rc\fd", "a b c d"},
		{"a lone tab", "a\tb", "a b"},
		{"string", `"a  /* b */"  c`, `"a  /* b */" c`},
		{"unquoted url", "url(  a  )  b", "url(  a  ) b"},
		{"escaped space", `a\  b`, `a\  b`},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sheet := parse(test.source)
			if got := sheet.Normalized(sheet.Within); got != test.want {
				t.Errorf("Normalized(%q) = %q, want %q", test.source, got, test.want)
			}
		})
	}
}

func TestNormalizedDropsLineComments(t *testing.T) {
	t.Parallel()

	source := "a // b\n\tc"
	dialect := &estilo.Dialect{LineComments: true}
	sheet := estilo.Parse(source, dialect)

	if got := sheet.Normalized(sheet.Within); got != "a c" {
		t.Errorf("Normalized(%q) = %q, want %q", source, got, "a c")
	}
}

func TestNormalizedClipsTokensToTheSpan(t *testing.T) {
	t.Parallel()

	sheet := parse("abc  def ghi")
	if got := sheet.Normalized(estilo.Span{Start: 1, End: 7}); got != "bc de" {
		t.Errorf("Normalized = %q, want %q", got, "bc de")
	}
}

func TestNormalizedOfAnEmptyOrInvertedSpanIsEmpty(t *testing.T) {
	t.Parallel()

	sheet := parse("abcdefghij")
	for _, span := range []estilo.Span{{Start: 3, End: 3}, {Start: 5, End: 3}} {
		if got := sheet.Normalized(span); got != "" {
			t.Errorf("Normalized(%v) = %q, want it empty", span, got)
		}
	}
}

func TestCallsOfNoTokensYieldsNothing(t *testing.T) {
	t.Parallel()

	sheet := parse("")
	for call := range sheet.Calls(nil) {
		t.Errorf("Calls(nil) yielded %v", call)
	}
}

func TestIterationStopsWhenTheLoopBreaks(t *testing.T) {
	t.Parallel()

	sheet := parse(".a { b: f(g(x)) } .c {}")
	for range sheet.Classes() {
		break
	}

	for range sheet.Calls(sheet.Tokens) {
		break
	}
}

func TestNormalizedLeavesOutTextOutsideTheWindow(t *testing.T) {
	t.Parallel()

	source := "x /* y */ inside  it z"
	sheet := estilo.ParseWithin(source, estilo.Span{Start: 2, End: 20}, nil)

	got := sheet.Normalized(estilo.Span{Start: 0, End: len(source)})
	if got != "inside it" {
		t.Errorf("Normalized = %q, want %q", got, "inside it")
	}
}

func TestPreludeTextKeepsCustomPropertiesRaw(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   string
	}{
		{"selector", "a  ,\n b /* c */ {}", "a , b"},
		{"at-rule prelude", "@media  screen /* c */ and\n(x) {}", "screen and (x)"},
		{"declaration", "a { color :  red  /* c */  blue ; }", "red blue"},
		{"custom property", "a { --x:  a  /* c */\n b ; }", "a  /* c */\n b"},
		{"custom property with a flag", "a { --x: a  b !important }", "a  b"},
		{"empty custom property", "a { --x: ; }", ""},
		{
			"comments around a custom property",
			"a { --x: /* c */ a /* d */ ; }",
			"/* c */ a /* d */",
		},
		{"comment before a flag", "a { --x: a /* c */ !important /* d */; }", "a /* c */"},
		{"only a comment", "a { --x:/* c */; }", "/* c */"},
		{"comment before the colon", "a { --x /* c */ :  a }", "a"},
		{"escaped custom property", `a { \2d-x: a  b }`, "a  b"},
		{"property with one dash", "a { -x-: c  d }", "c d"},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sheet := parse(test.source)
			if got := sheet.PreludeText(lastNode(sheet)); got != test.want {
				t.Errorf("PreludeText in %q = %q, want %q", test.source, got, test.want)
			}
		})
	}
}

func TestCallsFindsEveryCallWithItsArguments(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"identifier", "a { color: v-bind(color) }", []string{"v-bind|color|v-bind(color)"}},
		{
			"single-quoted string", "a { color: v-bind('theme.color') }",
			[]string{"v-bind|theme.color|v-bind('theme.color')"},
		},
		{
			"double-quoted string", `a { width: v-bind("a + b") }`,
			[]string{`v-bind|a + b|v-bind("a + b")`},
		},
		{
			"string among whitespace and comments", `a { width: v-bind( /* c */ "x" ) }`,
			[]string{`v-bind|x|v-bind( /* c */ "x" )`},
		},
		{
			"string with an escaped quote", `a { width: v-bind('it\'s') }`,
			[]string{`v-bind|it\'s|v-bind('it\'s')`},
		},
		{
			"two strings", `a { width: v-bind("a" "b") }`,
			[]string{`v-bind|"a" "b"|v-bind("a" "b")`},
		},
		{
			"nested", "a { width: calc(1px + v-bind(x)) }",
			[]string{"calc|1px + v-bind(x)|calc(1px + v-bind(x))", "v-bind|x|v-bind(x)"},
		},
		{
			"inside blocks", "a { --x: [{ (v-bind(x)) }] }",
			[]string{"v-bind|x|v-bind(x)"},
		},
		{
			"a parenthesis inside a square block", "a { --x: f([)]) }",
			[]string{"f|[)]|f([)])"},
		},
		{
			"parentheses inside an unclosed square block", "a { --x: f([)x) }",
			[]string{"f|[)x) }|f([)x) }"},
		},
		{"uppercase url", "a { b: URL(a) }", []string{"URL|a|URL(a)"}},
		{"inside a comment or a string", `a { content: "v-bind(x)" /* v-bind(y) */ }`, nil},
		{"unclosed", "a { color: v-bind(", []string{"v-bind||v-bind("}},
		{"unclosed with arguments", "a { color: v-bind(a, f(b", []string{
			"v-bind|a, f(b|v-bind(a, f(b", "f|b|f(b",
		}},
		{"unclosed string", "a { color: v-bind('x", []string{"v-bind|x|v-bind('x"}},
		{
			"unclosed string ending in an escaped quote", `a { color: v-bind('x\'`,
			[]string{`v-bind|x\'|v-bind('x\'`},
		},
		{"quoted url", `a { b: url( "a.png" ) }`, []string{`url|a.png|url( "a.png" )`}},
		{"unquoted url", "a { b: url( a.png ) }", []string{"url|a.png|url( a.png )"}},
		{"url ending in an escaped space", `a { b: url(a\ ) }`, []string{`url|a\ |url(a\ )`}},
		{"unclosed url", "a { b: url( a", []string{"url|a|url( a"}},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sheet := parse(test.source)

			var got []string
			for call := range sheet.Calls(lastNode(sheet).Prelude) {
				got = append(got, sheet.Text(call.Name)+"|"+sheet.Text(call.Arguments)+"|"+
					sheet.Text(call.Span))
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("Calls in %q = %q, want %q", test.source, got, test.want)
			}
		})
	}
}

func TestClassesSkipsTheChosenPseudoClasses(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"compound and list", ".a .b:hover, .c {}", []string{"a", "b", "c"}},
		{"skipped pseudo-class", ":global(.x) .y {}", []string{"y"}},
		{"skipped name in another case", `:GL\6f bal(:is(.x) .y) .z {}`, []string{"z"}},
		{"brackets inside a skipped pseudo-class", ":global([x] .y) .z {}", []string{"z"}},
		{"other pseudo-classes", ":is(.a, .b):not(.c) {}", []string{"a", "b", "c"}},
		{"nested rules", ".a { .b {} &.c {} }", []string{"a", "b", "c"}},
		{"inside an at-rule", "@media screen { .a {} }", []string{"a"}},
		{"at-rule prelude", "@supports selector(.a) { .b {} }", []string{"b"}},
		{"escaped name", `.a\:b {}`, []string{`a\:b`}},
		{"comments", ".a:/* c */global(.x)./* d */b {}", []string{"a", "b"}},
		{"number", ".5 {} @keyframes k { 50% {} }", nil},
		{"dot without a name", ". a {}", nil},
	}

	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			sheet := parse(test.source)

			var got []string
			for name := range sheet.Classes("global") {
				got = append(got, sheet.Text(name))
			}

			if !slices.Equal(got, test.want) {
				t.Errorf("Classes in %q = %q, want %q", test.source, got, test.want)
			}
		})
	}
}

func TestClassesHaveOffsetsInTheHost(t *testing.T) {
	t.Parallel()

	host := `<template><p :class="$style.x"/></template><style module>.a{} .b{}</style>`
	within := estilo.Span{
		Start: strings.Index(host, "module>") + len("module>"),
		End:   strings.Index(host, "</style>"),
	}
	sheet := estilo.ParseWithin(host, within, nil)

	want := []estilo.Span{
		{Start: strings.Index(host, "a{"), End: strings.Index(host, "a{") + 1},
		{Start: strings.Index(host, "b{"), End: strings.Index(host, "b{") + 1},
	}
	if got := slices.Collect(sheet.Classes()); !slices.Equal(got, want) {
		t.Errorf("Classes = %v, want %v", got, want)
	}
}
