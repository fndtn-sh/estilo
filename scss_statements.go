package estilo

import (
	"slices"
	"strings"
)

type scssContext struct {
	root           bool
	styleRule      bool
	mixin          bool
	contentBlock   bool
	control        bool
	unknown        bool
	function       bool
	properties     bool
	noDeclarations bool
	raw            []string
}

func checkSCSS(sheet *Sheet) []Error {
	check := &scssChecker{
		sheet: sheet,
		dialect: Dialect{
			LineComments:  true,
			Interpolation: true,
			Variables:     true,
			URLFunctions:  true,
		},
	}
	check.interpolations = newInterpolationReader(sheet.Source, &check.dialect)
	check.scratch, check.seen = check.tokenBuffer[:0], check.nameBuffer[:0]
	check.statements(sheet.Nodes, scssContext{root: true})

	return check.errors
}

func (c scssContext) allowsDeclarations() bool {
	return c.styleRule || c.unknown || c.mixin || c.contentBlock
}

func (c *scssChecker) statements(nodes []Node, around scssContext) {
	unterminated := false

	for index := range nodes {
		node := &nodes[index]

		switch node.Kind {
		case AtRuleNode:
			c.atRule(nodes, index, around)
		case RuleNode:
			c.rule(node, around)
		case DeclarationNode:
			c.declaration(node, around)
		default:
			if !unterminated {
				c.comment(node)
			}

			continue
		}

		unterminated = node.Block == nil && c.statementEnd(node) == c.index(node.End)
	}
}

func (c *scssChecker) comment(node *Node) {
	text := c.sheet.Source[node.Start:node.End]
	if !strings.HasPrefix(text, "/*") || !strings.Contains(text, "#{") {
		return
	}

	index := c.index(node.Start)
	p := c.parser(tokenRange{from: index, to: index + 1}, node.Span)
	p.embedded(0)
	c.finish(p)
}

func (c *scssChecker) rule(node *Node, around scssContext) {
	if around.function {
		c.report(node.Span, ErrMisplacedRule)

		return
	}

	selector := tokenRange{
		from: c.index(node.Start),
		to:   c.index(node.Block.Start - len("{")),
	}
	p := c.parser(selector, node.Span)
	p.raw(true)
	c.finish(p)

	inner := around
	inner.styleRule, inner.properties, inner.noDeclarations = true, false, false
	c.block(node.Children, inner)
}

func (p *scssParser) raw(selector bool) {
	for p.pos < len(p.tokens) && !p.failed {
		if selector && (p.isDelim(p.pos, "!") || p.kind(p.pos) == SemicolonToken) {
			p.fail(ErrInvalidRule, p.pos)

			return
		}

		p.rawToken()
	}
}

func (p *scssParser) rawToken() TokenKind {
	index := p.pos
	kind := p.kind(index)

	switch kind {
	case InterpolationToken:
		p.interpolation()
	case StringToken, URLToken:
		p.pos++
		p.embedded(index)
	default:
		p.pos++
	}

	return kind
}

func (c *scssChecker) declaration(node *Node, around scssContext) {
	name := c.name(node)
	variable := strings.HasPrefix(name, "$") || strings.Contains(name, ".$")

	switch {
	case variable:
		c.variable(node, name)
	case around.function, around.noDeclarations,
		around.properties && strings.HasPrefix(name, "--"):
		c.report(node.Span, ErrMisplacedDeclaration)
	default:
		c.property(node, around)
	}
}

func (c *scssChecker) variable(node *Node, name string) {
	_, variable, namespaced := strings.Cut(name, ".$")
	p := c.parser(c.value(node), node.Span)

	if namespaced && isPrivate(variable) {
		p.fail(ErrInvalidExpression, 0)
		p.err.Span = node.Name
	}

	if p.expression(stopNever, false) {
		p.flags(namespaced)
	}

	c.finish(p)
}

func (p *scssParser) flags(namespaced bool) {
	for !p.failed {
		p.skip()

		if p.pos >= len(p.tokens) {
			return
		}

		bang := p.pos
		name := p.flagName(bang)

		if !p.isDelim(bang, "!") || name == "" {
			p.fail(ErrInvalidExpression, bang)

			return
		}

		switch name {
		case defaultFlag:
		case "global":
			if namespaced {
				p.failFlag(bang)
			}
		default:
			p.failFlag(bang)
		}

		p.pos = bang + flagTokens
	}
}

func (p *scssParser) flagName(bang int) string {
	if !p.adjacentKind(bang+1, IdentToken) {
		return ""
	}

	return Unescape(p.text(bang + 1))
}

func (c *scssChecker) property(node *Node, around scssContext) {
	name := c.name(node)
	value := c.value(node)

	p := c.parser(tokenRange{from: c.index(node.Name.Start), to: value.from}, node.Span)
	p.raw(false)
	c.finish(p)

	if p.failed {
		return
	}

	p = c.parser(value, node.Span)

	switch {
	case strings.HasPrefix(name, "--"),
		namesInclude(around.raw, name):
		p.raw(false)
	case node.Block != nil && p.exhausted():
	default:
		p.expression(stopNever, false)
		p.expectEnd(ErrInvalidExpression)
	}

	c.finish(p)

	if node.Block != nil {
		inner := around
		inner.properties, inner.noDeclarations = true, false
		c.block(node.Children, inner)
	}
}

func (c *scssChecker) block(nodes []Node, around scssContext) {
	around.root = false
	c.statements(nodes, around)
}

func (c *scssChecker) atRule(nodes []Node, index int, around scssContext) {
	node := &nodes[index]
	name := c.ruleName(node)

	if strings.Contains(name, "#{") {
		c.atRuleName(node)
	}

	if (name == elseName || name == elseIfName) && c.continuesIf(nodes, index) {
		c.elseRule(node, name, around)

		return
	}

	if !c.allowed(node, name, around) {
		c.report(node.Span, ErrMisplacedAtRule)

		return
	}

	if around.root && strings.HasPrefix(c.name(node), "@charset") {
		c.charsetRule(node)

		return
	}

	ruleFor(name)(c, node, around)
}

func (c *scssChecker) allowed(node *Node, name string, around scssContext) bool {
	switch {
	case around.function:
		return among(name,
			"@debug", "@each", "@error", "@for", ifName, "@return", "@warn", "@while")
	case around.properties && !among(name,
		"@content", "@debug", "@each", "@error", "@for", ifName, "@include", "@warn", "@while"):
		return false
	default:
		return c.allowedHere(node, name, around)
	}
}

func (c *scssChecker) allowedHere(node *Node, name string, around scssContext) bool {
	switch name {
	case elseName, "@return":
		return false
	case "@content":
		return around.mixin
	case "@extend":
		return around.styleRule || around.mixin || around.contentBlock
	case "@mixin":
		return around.declaresCallables()
	case "@function":
		return around.declaresCallables() || c.isCSSFunction(node)
	default:
		return true
	}
}

func (c scssContext) declaresCallables() bool {
	return !c.mixin && !c.contentBlock && !c.control
}

func among(name string, names ...string) bool {
	return slices.Contains(names, name)
}

func (c *scssChecker) isCSSFunction(node *Node) bool {
	return len(node.Prelude) > 0 &&
		strings.HasPrefix(c.sheet.Source[node.Prelude[0].Start:], "--")
}

func (c *scssChecker) continuesIf(nodes []Node, index int) bool {
	previous := index - 1
	for previous >= 0 && nodes[previous].Kind == CommentNode {
		previous--
	}

	if previous < 0 || !c.opensElse(&nodes[previous]) {
		return false
	}

	between := c.sheet.Tokens[c.index(nodes[previous].End):c.index(nodes[index].Start)]

	return !slices.ContainsFunc(between, func(token Token) bool {
		return !isTrivia(token.Kind)
	})
}

func (c *scssChecker) opensElse(node *Node) bool {
	if node.Kind != AtRuleNode {
		return false
	}

	switch c.ruleName(node) {
	case ifName, elseIfName:
		return true
	case elseName:
		return c.elseIf(node)
	default:
		return false
	}
}

func (c *scssChecker) elseIf(node *Node) bool {
	if c.ruleName(node) == elseIfName {
		return true
	}

	if len(node.Prelude) == 0 {
		return false
	}

	first := node.Prelude[0]
	word := c.sheet.Source[first.Start:first.End]

	if first.Kind == FunctionToken {
		word = strings.TrimSuffix(word, "(")
	} else if first.Kind != IdentToken {
		return false
	}

	return strings.EqualFold(Unescape(word), "if")
}

func (c *scssChecker) elseRule(node *Node, name string, around scssContext) {
	if node.Block == nil && name == elseIfName {
		c.report(node.Span, ErrMissingBlock)
	}

	p := c.preludeParser(node)

	if name == elseIfName || p.scanKeyword("if") {
		p.expression(stopNever, false)
	}

	p.expectEnd(ErrInvalidPrelude)
	c.finish(p)
	c.controlBlock(node, around)
}

func (c *scssChecker) controlBlock(node *Node, around scssContext) {
	inner := around
	inner.control = true
	c.block(node.Children, inner)
}

type ruleChecker func(check *scssChecker, node *Node, around scssContext)

//nolint:cyclop // a lookup table: one case per kind of at-rule, no logic
func ruleFor(name string) ruleChecker {
	switch name {
	case "@if", "@while", "@return", "@debug", "@warn", "@error":
		return (*scssChecker).expressionRule
	case "@each":
		return (*scssChecker).eachRule
	case "@for":
		return (*scssChecker).forRule
	case "@mixin":
		return (*scssChecker).mixinRule
	case "@function":
		return (*scssChecker).functionRule
	case "@include":
		return (*scssChecker).includeRule
	case "@content":
		return (*scssChecker).contentRule
	case "@extend":
		return (*scssChecker).extendRule
	case "@at-root":
		return (*scssChecker).atRootRule
	case "@use":
		return (*scssChecker).useRule
	case "@forward":
		return (*scssChecker).forwardRule
	case "@import":
		return (*scssChecker).importRule
	case "@media":
		return (*scssChecker).mediaRule
	case "@supports":
		return (*scssChecker).supportsRule
	case "@-moz-document":
		return (*scssChecker).mozDocumentRule
	default:
		return (*scssChecker).unknownRule
	}
}

func (c *scssChecker) preludeParser(node *Node) *scssParser {
	return c.parser(c.prelude(node), node.Span)
}

func (c *scssChecker) expressionRule(node *Node, around scssContext) {
	p := c.preludeParser(node)
	p.expression(stopNever, false)
	p.expectEnd(ErrInvalidExpression)
	c.finish(p)

	if name := c.ruleName(node); name == ifName || name == "@while" {
		c.controlBlock(node, around)
	}
}

func (c *scssChecker) unknownRule(node *Node, around scssContext) {
	p := c.preludeParser(node)
	p.skip()

	if p.isDelim(p.pos, "!") {
		p.fail(ErrInvalidPrelude, p.pos)
	}

	p.raw(false)
	c.finish(p)

	inner := around
	inner.unknown, inner.noDeclarations = true, false

	if raw := scssAtRule(c.name(node)[len("@"):]).rawDeclarations; raw != nil {
		inner.raw = raw
	}

	c.block(node.Children, inner)
}

func (c *scssChecker) atRuleName(node *Node) {
	from := c.index(node.Name.Start)
	p := c.parser(tokenRange{from: from, to: c.index(node.Name.End)}, node.Span)
	p.raw(false)
	c.finish(p)
}
