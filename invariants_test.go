package estilo_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/fndtn-sh/estilo"
)

type checker struct {
	t     testing.TB
	sheet *estilo.Sheet
}

func checkSheet(tb testing.TB, sheet *estilo.Sheet) {
	tb.Helper()

	check := &checker{t: tb, sheet: sheet}
	if !check.window() {
		return
	}

	tokensCover := check.tokens()

	check.nodes(sheet.Nodes, sheet.Within)
	check.errors()

	walked := walk(sheet.Nodes, nil)
	check.iteration(walked)

	if !tokensCover || len(sheet.Errors) > 0 {
		return
	}

	check.covered(sheet.Within, sheet.Nodes, []estilo.TokenKind{
		estilo.WhitespaceToken, estilo.CommentToken, estilo.SemicolonToken, estilo.CDOToken,
		estilo.CDCToken,
	})

	blockBlanks := []estilo.TokenKind{
		estilo.WhitespaceToken, estilo.CommentToken, estilo.SemicolonToken,
	}

	for _, node := range walked {
		if node.Block != nil {
			check.covered(*node.Block, node.Children, blockBlanks)
		}
	}
}

func (check *checker) window() bool {
	within := check.sheet.Within
	if within.Start < 0 || within.End > len(check.sheet.Source) || within.Start > within.End {
		check.t.Errorf("window %v is outside the source of %d bytes", within,
			len(check.sheet.Source))

		return false
	}

	return true
}

func (check *checker) within(what string, span, outer estilo.Span) bool {
	if span.Start < outer.Start || span.End > outer.End || span.Start > span.End {
		check.t.Errorf("%s span %v is outside %v", what, span, outer)

		return false
	}

	return true
}

func (check *checker) slice(span estilo.Span) string {
	return check.sheet.Source[span.Start:span.End]
}

func (check *checker) tokens() bool {
	within := check.sheet.Within
	offset := within.Start

	if strings.HasPrefix(check.slice(within), "\uFEFF") {
		offset += len("\uFEFF")
	}

	for index, token := range check.sheet.Tokens {
		if token.Start != offset {
			check.t.Errorf("token %d %s %v does not start where the one before it ends, at %d",
				index, token.Kind, token.Span, offset)

			return false
		}

		if token.End <= token.Start || token.End > within.End {
			check.t.Errorf("token %d %s %v is empty or outside the window %v", index, token.Kind,
				token.Span, within)

			return false
		}

		if token.Kind.String() == "unknown" {
			check.t.Errorf("token %d %v has unknown kind %d", index, token.Span, token.Kind)
		}

		offset = token.End
	}

	if offset != within.End {
		check.t.Errorf("tokens end at %d, the window %v at %d", offset, within, within.End)

		return false
	}

	return true
}

func (check *checker) nodes(nodes []estilo.Node, outer estilo.Span) {
	previous := outer.Start

	for index := range nodes {
		node := &nodes[index]
		if !check.within(fmt.Sprintf("%s at %d", node.Kind, node.Start), node.Span, outer) {
			continue
		}

		if node.Start < previous {
			check.t.Errorf("%s %v overlaps or precedes the node before it, ending at %d",
				node.Kind, node.Span, previous)
		}

		previous = node.End

		check.node(node)
	}
}

func (check *checker) node(node *estilo.Node) {
	what := fmt.Sprintf("%s at %d", node.Kind, node.Start)

	if node.Kind.String() == "unknown" {
		check.t.Errorf("node %v has unknown kind %d", node.Span, node.Kind)
	}

	if !check.name(what, node) {
		return
	}

	after, ok := check.prelude(what, node)
	if !ok {
		return
	}

	after, ok = check.flags(what, node, after)
	if !ok {
		return
	}

	check.block(what, node, after)
}

func (check *checker) name(what string, node *estilo.Node) bool {
	named := node.Name.Start != node.Name.End
	if named && !check.within(what+" name", node.Name, node.Span) {
		return false
	}

	switch node.Kind {
	case estilo.AtRuleNode:
		if !strings.HasPrefix(check.slice(node.Name), "@") {
			check.t.Errorf("%s has name %q, which is not an at-keyword", what,
				check.slice(node.Name))
		}
	case estilo.DeclarationNode:
		if !named {
			check.t.Errorf("%s has an empty name", what)
		}
	default:
		if named {
			check.t.Errorf("%s has name %q", what, check.slice(node.Name))
		}
	}

	return true
}

func (check *checker) prelude(what string, node *estilo.Node) (int, bool) {
	after := max(node.Start, node.Name.End)
	prelude := node.Prelude

	if len(prelude) == 0 {
		return after, true
	}

	if node.Kind == estilo.CommentNode {
		check.t.Errorf("%s has a prelude", what)
	}

	if !isSubslice(prelude, check.sheet.Tokens) {
		check.t.Errorf("%s has a prelude that is not a subslice of the sheet's tokens", what)

		return after, false
	}

	span := estilo.Span{Start: prelude[0].Start, End: prelude[len(prelude)-1].End}
	if !check.within(what+" prelude", span, node.Span) {
		return after, false
	}

	if span.Start < after {
		check.t.Errorf("%s prelude %v starts before its name ends, at %d", what, span, after)
	}

	for _, edge := range []estilo.Token{prelude[0], prelude[len(prelude)-1]} {
		if edge.Kind == estilo.WhitespaceToken || edge.Kind == estilo.CommentToken ||
			edge.Kind == estilo.LineCommentToken {
			check.t.Errorf("%s prelude %q is not trimmed", what, check.slice(span))
		}
	}

	return span.End, true
}

func isSubslice(part, tokens []estilo.Token) bool {
	index, found := slices.BinarySearchFunc(tokens, part[0].Start,
		func(token estilo.Token, start int) int {
			return token.Start - start
		})

	return found && index+len(part) <= len(tokens) && &tokens[index] == &part[0]
}

func (check *checker) flags(what string, node *estilo.Node, after int) (int, bool) {
	if len(node.Flags) > 0 && node.Kind == estilo.CommentNode {
		check.t.Errorf("%s has flags", what)
	}

	for _, flag := range node.Flags {
		if !check.within(what+" flag", flag, node.Span) {
			return after, false
		}

		if flag.Start < after {
			check.t.Errorf("%s flag %v starts before %d, the end of what precedes it", what, flag,
				after)
		}

		if !strings.HasPrefix(check.slice(flag), "!") {
			check.t.Errorf("%s flag %q does not start with !", what, check.slice(flag))
		}

		after = flag.End
	}

	return after, true
}

func (check *checker) block(what string, node *estilo.Node, after int) {
	if node.Block == nil {
		if len(node.Children) > 0 {
			check.t.Errorf("%s has children but no block", what)
		}

		return
	}

	block := *node.Block
	if !check.within(what+" block", block, node.Span) {
		return
	}

	if node.Kind == estilo.CommentNode {
		check.t.Errorf("%s has a block", what)
	}

	if block.Start <= after || check.sheet.Source[block.Start-1] != '{' {
		check.t.Errorf("%s block %v does not follow a { after its prelude and flags, ending at %d",
			what, block, after)
	}

	check.nodes(node.Children, block)
}

func (check *checker) errors() {
	codes := estilo.ErrorCodes()

	for _, found := range check.sheet.Errors {
		check.within("error "+string(found.Code), found.Span, check.sheet.Within)

		if !slices.Contains(codes, found.Code) {
			check.t.Errorf("error %v has code %q, which ErrorCodes does not list", found.Span,
				found.Code)
		}
	}

	if !slices.IsSortedFunc(check.sheet.Errors, func(left, right estilo.Error) int {
		return left.Start - right.Start
	}) {
		check.t.Errorf("errors are not sorted by start: %v", check.sheet.Errors)
	}
}

func walk(nodes []estilo.Node, walked []*estilo.Node) []*estilo.Node {
	for index := range nodes {
		walked = append(walked, &nodes[index])
		walked = walk(nodes[index].Children, walked)
	}

	return walked
}

func (check *checker) iteration(walked []*estilo.Node) {
	iterated := slices.Collect(check.sheet.All())
	if !slices.Equal(iterated, walked) {
		check.t.Errorf("All yields %d nodes, the tree holds %d", len(iterated), len(walked))
	}

	if !slices.IsSortedFunc(iterated, func(left, right *estilo.Node) int {
		return left.Start - right.Start
	}) {
		check.t.Error("All does not yield nodes in source order")
	}
}

func (check *checker) covered(
	container estilo.Span,
	children []estilo.Node,
	exempt []estilo.TokenKind,
) {
	tokens := check.sheet.Tokens

	index, _ := slices.BinarySearchFunc(tokens, container.Start,
		func(token estilo.Token, start int) int {
			return token.Start - start
		})
	child := 0

	for ; index < len(tokens) && tokens[index].Start < container.End; index++ {
		token := tokens[index]
		for child < len(children) && children[child].End <= token.Start {
			child++
		}

		if child < len(children) && children[child].Start <= token.Start &&
			token.End <= children[child].End {
			continue
		}

		if slices.Contains(exempt, token.Kind) {
			continue
		}

		check.t.Errorf("%s token %v %q of %v is in no node, and the sheet has no error",
			token.Kind, token.Span, check.slice(token.Span), container)

		return
	}
}
