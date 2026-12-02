package estilo

import (
	"bytes"
	"strings"
	"unicode"
)

const keyframesName = "@keyframes"

// Tailwind returns a new dialect of Tailwind CSS 4.3.5, which reads declarations at the top level
// and checks the Tailwind at-rules.
func Tailwind() *Dialect {
	return &Dialect{
		TopLevelDeclarations: true,
		TopLevelSemicolons:   true,
		WildcardProperties:   true,
		atRules:              tailwindAtRule,
		grammar:              checkTailwind,
	}
}

func tailwindAtRule(name string) atRule {
	switch name {
	case importName, "reference":
		return atRule{}
	case "utility":
		return atRule{block: blockRequired, placement: placedAtTopLevel}
	case "custom-variant", "source", "config":
		return atRule{placement: placedAtTopLevel}
	case "plugin":
		return atRule{contents: contentsDeclarations, placement: placedAtTopLevel}
	case "apply":
		return atRule{inDeclarations: true}
	case "keyframes":
		keyframes := cssAtRule(name)
		keyframes.placement = placedAnywhere

		return keyframes
	default:
		return cssAtRule(name)
	}
}

type tailwindChecker struct {
	sheet  *Sheet
	errors []Error
}

type tailwindContext struct {
	parent      string
	topLevel    bool
	inStyleRule bool
	inKeyframes bool
}

func checkTailwind(sheet *Sheet) []Error {
	check := &tailwindChecker{sheet: sheet}
	check.nodes(sheet.Nodes, tailwindContext{topLevel: true})

	return check.errors
}

func (c *tailwindChecker) nodes(nodes []Node, around tailwindContext) {
	for index := range nodes {
		c.node(&nodes[index], around)
	}
}

func (c *tailwindChecker) node(node *Node, around tailwindContext) {
	switch node.Kind {
	case RuleNode:
		c.nodes(
			node.Children,
			tailwindContext{inStyleRule: true, inKeyframes: around.inKeyframes},
		)
	case AtRuleNode:
		c.atRule(node, around)
	default:
	}
}

func (c *tailwindChecker) atRule(node *Node, around tailwindContext) {
	name := c.name(node)

	if around.topLevel && c.isCustomVariant(node, name) {
		c.customVariant(node)

		return
	}

	switch name {
	case "@utility":
		c.utility(node, around)
	case "@theme":
		c.theme(node)
	case "@source", "@config":
		c.sourceOrConfig(node)
	case "@apply":
		c.apply(node, around)
	case keyframesName:
		c.keyframes(node, around)
	default:
	}

	c.nodes(node.Children, tailwindContext{
		parent:      name,
		inStyleRule: around.inStyleRule,
		inKeyframes: around.inKeyframes || name == keyframesName,
	})
}

func (c *tailwindChecker) isCustomVariant(node *Node, name string) bool {
	switch name {
	case "@custom-variant":
		return true
	case "@variant":
		return !hasContents(node) || c.holdsSlot(node.Children)
	default:
		return false
	}
}

func (c *tailwindChecker) customVariant(node *Node) {
	body, selector := hasContents(node), c.hasSelector(node)

	if body && selector {
		c.report(node, ErrUnexpectedBlock)
	}

	if !body && !selector {
		c.report(node, ErrMissingBlock)
	}
}

func (c *tailwindChecker) holdsSlot(nodes []Node) bool {
	for index := range nodes {
		node := &nodes[index]
		if node.Kind == AtRuleNode && c.name(node) == "@slot" {
			return true
		}

		if c.holdsSlot(node.Children) {
			return true
		}
	}

	return false
}

func (c *tailwindChecker) theme(node *Node) {
	for index := range node.Children {
		child := &node.Children[index]

		switch child.Kind {
		case DeclarationNode:
			if !strings.HasPrefix(c.name(child), "--") {
				c.report(child, ErrMisplacedDeclaration)
			}
		case RuleNode:
			c.report(child, ErrMisplacedRule)
		case AtRuleNode:
			if c.name(child) != keyframesName {
				c.report(child, ErrMisplacedAtRule)
			}
		default:
		}
	}
}

func (c *tailwindChecker) sourceOrConfig(node *Node) {
	if hasContents(node) {
		c.report(node, ErrUnexpectedBlock)
	}
}

func (c *tailwindChecker) utility(node *Node, around tailwindContext) {
	if around.topLevel && node.Block != nil && !hasContents(node) {
		c.report(node, ErrMissingBlock)
	}
}

func (c *tailwindChecker) keyframes(node *Node, around tailwindContext) {
	if around.inStyleRule && around.parent != "@theme" {
		c.report(node, ErrMisplacedAtRule)
	}
}

func (c *tailwindChecker) apply(node *Node, around tailwindContext) {
	if around.inKeyframes || around.parent == "@plugin" {
		c.report(node, ErrMisplacedAtRule)

		return
	}

	custom, utilities := false, false

	for part := range strings.FieldsFuncSeq(c.params(node, false), isJSWhitespace) {
		if strings.HasPrefix(part, "--") {
			custom = true

			continue
		}

		utilities = true
	}

	if custom == utilities {
		c.report(node, ErrInvalidRule)

		return
	}

	if utilities && hasContents(node) {
		c.report(node, ErrUnexpectedBlock)
	}
}

func (c *tailwindChecker) hasSelector(node *Node) bool {
	params := c.params(node, true)

	separator := topLevelSpace(params)
	if separator < 0 {
		return false
	}

	selector := params[separator+1:]

	return selector != "" && selector[0] != ' '
}

func topLevelSpace(params string) int {
	closers := []byte{}

	for index := 0; index < len(params); index++ {
		char := params[index]
		if len(closers) == 0 && char == ' ' {
			return index
		}

		switch char {
		case '\\':
			index++
		case '"', '\'':
			index = closingQuote(params, index)
		case '(', '[', '{':
			closers = append(closers, closingBracket(char))
		case ')', ']', '}':
			closers, _ = bytes.CutSuffix(closers, []byte{char})
		default:
		}
	}

	return -1
}

func closingQuote(text string, open int) int {
	index := open + 1
	for ; index < len(text); index++ {
		if text[index] == '\\' {
			index++

			continue
		}

		if text[index] == text[open] {
			return index
		}
	}

	return index
}

func closingBracket(opener byte) byte {
	switch opener {
	case '(':
		return ')'
	case '[':
		return ']'
	default:
		return '}'
	}
}

func (c *tailwindChecker) params(node *Node, collapse bool) string {
	var params strings.Builder

	for _, token := range node.Prelude {
		text := c.sheet.Source[token.Start:token.End]

		switch {
		case token.Kind == CommentToken:
		case token.Kind == WhitespaceToken && collapse:
			collapseWhitespace(&params, text, c.sheet.Source[token.End:])
		default:
			params.WriteString(text)
		}
	}

	return strings.TrimSpace(params.String())
}

func collapseWhitespace(params *strings.Builder, text, after string) {
	for index := range len(text) {
		next := after
		if index+1 < len(text) {
			next = text[index+1:]
		}

		char := text[index]
		if isCollapsible(char) && startsWithCollapsible(next) {
			continue
		}

		if char != '\n' {
			params.WriteByte(char)

			continue
		}

		written := params.String()
		if written != "" && !isCollapsible(written[len(written)-1]) {
			params.WriteByte(' ')
		}
	}
}

func startsWithCollapsible(text string) bool {
	return text != "" && isCollapsible(text[0]) || strings.HasPrefix(text, "\r\n")
}

func isCollapsible(char byte) bool {
	return char == ' ' || char == '\t' || char == '\n'
}

func hasContents(node *Node) bool {
	for index := range node.Children {
		if node.Children[index].Kind != CommentNode {
			return true
		}
	}

	return false
}

func (c *tailwindChecker) name(node *Node) string {
	return c.sheet.Source[node.Name.Start:node.Name.End]
}

func isJSWhitespace(char rune) bool {
	return char == byteOrderMark || char != '\u0085' && unicode.IsSpace(char)
}

func (c *tailwindChecker) report(node *Node, code ErrorCode) {
	c.errors = append(c.errors, Error{Span: node.Span, Code: code})
}
