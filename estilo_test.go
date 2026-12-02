package estilo_test

import (
	"strings"
	"testing"

	"github.com/fndtn-sh/estilo"
)

func TestParseWithinReadsOnlyTheWindow(t *testing.T) {
	t.Parallel()

	source := `x { y: z } <style>a { b: c }</style> d { e: f }`
	within := estilo.Span{
		Start: strings.Index(source, "a {"),
		End:   strings.Index(source, "</style>"),
	}
	sheet := estilo.ParseWithin(source, within, nil)

	if len(sheet.Errors) > 0 {
		t.Fatalf("errors %v", sheet.Errors)
	}

	for _, token := range sheet.Tokens {
		if token.Start < within.Start || token.End > within.End {
			t.Fatalf("token %v is outside the window %v", token.Span, within)
		}
	}

	if len(sheet.Nodes) != 1 {
		t.Fatalf("%d top-level nodes, want 1", len(sheet.Nodes))
	}

	rule := sheet.Nodes[0]
	if rule.Span != within || source[rule.Block.Start:rule.Block.End] != " b: c " {
		t.Errorf("rule %v block %v, want the window %v and the text inside its braces", rule.Span,
			*rule.Block, within)
	}

	declaration := rule.Children[0]
	if source[declaration.Start:declaration.End] != "b: c" ||
		source[declaration.Name.Start:declaration.Name.End] != "b" {
		t.Errorf("declaration %v name %v, want b: c and b", declaration.Span, declaration.Name)
	}
}

func TestParseWithinEndsAtTheWindow(t *testing.T) {
	t.Parallel()

	source := `a { b: c; d: e }`
	within := estilo.Span{Start: 0, End: strings.Index(source, ";")}
	sheet := estilo.ParseWithin(source, within, nil)

	want := []estilo.Error{{Span: estilo.Span{Start: 2, End: 3}, Code: estilo.ErrUnclosedBlock}}
	if len(sheet.Errors) != 1 || sheet.Errors[0] != want[0] {
		t.Errorf("errors %v, want %v", sheet.Errors, want)
	}

	if len(sheet.Nodes) != 1 || sheet.Nodes[0].End != within.End ||
		sheet.Nodes[0].Children[0].End != within.End {
		t.Errorf("nodes %v, want a rule and a declaration ending at %d", sheet.Nodes, within.End)
	}
}

func TestNestingTooDeep(t *testing.T) {
	t.Parallel()

	const levels = 600

	source := strings.Repeat("a{", levels) + strings.Repeat("}", levels)
	sheet := estilo.Parse(source, nil)

	deepest := estilo.Span{Start: 2*512 + 1, End: 2*512 + 2}
	if len(sheet.Errors) != 1 || sheet.Errors[0].Code != estilo.ErrNestingTooDeep ||
		sheet.Errors[0].Span != deepest {
		t.Fatalf("errors %v, want one %s at %v", sheet.Errors, estilo.ErrNestingTooDeep, deepest)
	}

	depth := 0
	for nodes := sheet.Nodes; len(nodes) > 0; nodes = nodes[0].Children {
		depth++

		if nodes[0].End != len(source)-depth+1 {
			t.Fatalf("rule at depth %d ends at %d, want %d", depth, nodes[0].End,
				len(source)-depth+1)
		}
	}

	if depth != 513 {
		t.Errorf("rules nest %d deep, want 513", depth)
	}
}

func TestNestingTooDeepInValues(t *testing.T) {
	t.Parallel()

	const levels = 600

	deep := strings.Repeat("f([", levels) + strings.Repeat("])", levels)

	for _, source := range []string{"a { b: " + deep + "; c: d }", "a { b: " + deep + " {} c: d }"} {
		sheet := estilo.Parse(source, nil)

		if len(sheet.Errors) != 1 || sheet.Errors[0].Code != estilo.ErrNestingTooDeep {
			t.Fatalf("errors %v, want one %s", sheet.Errors, estilo.ErrNestingTooDeep)
		}

		if children := sheet.Nodes[0].Children; len(children) != 2 {
			t.Errorf("%d children, want 2", len(children))
		}
	}
}

func TestNestingTooDeepInInterpolations(t *testing.T) {
	t.Parallel()

	const levels = 600

	sass := &estilo.Dialect{LineComments: true, Interpolation: true, URLFunctions: true}
	deep := strings.Repeat(`#{"`, levels) + strings.Repeat(`"}`, levels)

	for _, tail := range []string{")", " x)"} {
		source := "a{b:url(" + deep + tail + "}"
		sheet := estilo.Parse(source, sass)

		count := 0

		for _, found := range sheet.Errors {
			if found.Code == estilo.ErrNestingTooDeep {
				count++
			}
		}

		if count != 1 {
			t.Errorf("url(…%s: %d %s errors, want 1", tail, count, estilo.ErrNestingTooDeep)
		}
	}
}

func TestDeepInputsDoNotOverflowTheStack(t *testing.T) {
	t.Parallel()

	const levels = 200_000

	for _, opener := range []string{"a{", "(", "[", "f(", "{", "a{b:"} {
		source := strings.Repeat(opener, levels)
		sheet := estilo.Parse(source, nil)

		count := 0

		for _, found := range sheet.Errors {
			if found.Code == estilo.ErrNestingTooDeep {
				count++
			}
		}

		if count != 1 {
			t.Errorf("%q repeated: %d %s errors, want 1", opener, count, estilo.ErrNestingTooDeep)
		}
	}
}
