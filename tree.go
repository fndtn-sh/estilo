package estilo

import "iter"

// NodeKind is the kind of a Node.
type NodeKind uint8

const (
	// AtRuleNode is an at-rule such as @media (…) { … } or @import "a.css";.
	AtRuleNode NodeKind = iota
	// RuleNode is a qualified rule: a selector and its block.
	RuleNode
	// DeclarationNode is a property and its value, such as color: red !important.
	DeclarationNode
	// CommentNode is a comment that stands between rules or declarations.
	CommentNode
)

// String returns the kind's name in kebab-case, such as at-rule.
func (k NodeKind) String() string {
	names := [...]string{
		AtRuleNode:      "at-rule",
		RuleNode:        "rule",
		DeclarationNode: "declaration",
		CommentNode:     "comment",
	}

	if int(k) >= len(names) {
		return "unknown"
	}

	return names[k]
}

// Node is an at-rule, rule, declaration or comment.
type Node struct {
	Span

	// Kind tells at-rules, rules, declarations and comments apart.
	Kind NodeKind
	// Name is the at-keyword of an at-rule or the property of a declaration, empty otherwise.
	Name Span
	// Prelude is the selector, the at-rule prelude or the value without its flags, trimmed of
	// whitespace and comments. It is a subslice of Sheet.Tokens.
	Prelude []Token
	// Flags holds each flag after a value, such as !important.
	Flags []Span
	// Block is the span inside the braces, nil when there are none.
	Block *Span
	// Children holds the statements inside the block, in source order.
	Children []Node
}

// Sheet is the result of Parse and ParseWithin.
type Sheet struct {
	// Source is the text passed to the parser, the parts outside Within included.
	Source string
	// Within is the window of Source that was read.
	Within Span
	// Tokens covers every byte of Within but a leading U+FEFF, in source order.
	Tokens []Token
	// Nodes holds the top-level statements in source order.
	Nodes []Node
	// Errors holds the syntax errors sorted by start.
	Errors []Error
}

// All yields every node of the sheet in source order, each before its children.
func (s *Sheet) All() iter.Seq[*Node] {
	return func(yield func(*Node) bool) {
		yieldNodes(s.Nodes, yield)
	}
}

func yieldNodes(nodes []Node, yield func(*Node) bool) bool {
	for index := range nodes {
		if !yield(&nodes[index]) || !yieldNodes(nodes[index].Children, yield) {
			return false
		}
	}

	return true
}
