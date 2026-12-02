package estilo

import (
	"slices"
	"strings"
	"unicode/utf8"
)

func (p *scssParser) variableName() bool {
	p.skip()

	if p.kind(p.pos) != VariableToken {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return true
}

func (p *scssParser) expectKeyword(word string) bool {
	if !p.scanKeyword(word) {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	return true
}

func (c *scssChecker) eachRule(node *Node, around scssContext) {
	p := c.preludeParser(node)

	if p.variableName() {
		for p.scanComma() {
			p.variableName()
		}
	}

	if p.expectKeyword("in") {
		p.expression(stopNever, false)
		p.expectEnd(ErrInvalidExpression)
	}

	c.finish(p)
	c.controlBlock(node, around)
}

func (c *scssChecker) forRule(node *Node, around scssContext) {
	p := c.preludeParser(node)

	if p.variableName() && p.expectKeyword("from") && p.expression(stopForKeyword, false) {
		if p.stopsAt(stopForKeyword) {
			p.skip()
			p.pos++
			p.expression(stopNever, false)
			p.expectEnd(ErrInvalidExpression)
		} else {
			p.fail(ErrInvalidPrelude, p.pos)
		}
	}

	c.finish(p)
	c.controlBlock(node, around)
}

func (p *scssParser) callableName() (string, bool) {
	p.skip()

	if p.kind(p.pos) == URLToken {
		return p.emptyURLName()
	}

	if p.kind(p.pos) != IdentToken {
		return "", p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return Unescape(p.text(p.pos - 1)), true
}

func (p *scssParser) emptyURLName() (string, bool) {
	name, arguments, _ := strings.Cut(p.text(p.pos), "(")
	if strings.TrimSpace(strings.TrimSuffix(arguments, ")")) != "" {
		return "", p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	return Unescape(name), true
}

func (c *scssChecker) mixinRule(node *Node, around scssContext) {
	p := c.preludeParser(node)

	if name, ok := p.callableName(); ok {
		if strings.HasPrefix(name, "--") {
			p.fail(ErrInvalidPrelude, p.pos-1)
		}

		p.skip()

		if p.kind(p.pos) == OpenParenToken {
			p.parameters()
		}

		p.expectEnd(ErrInvalidPrelude)
	}

	c.finish(p)

	inner := around
	inner.mixin, inner.noDeclarations = true, false
	c.block(node.Children, inner)
}

func (c *scssChecker) functionRule(node *Node, around scssContext) {
	if c.isCSSFunction(node) {
		c.unknownRule(node, around)

		return
	}

	if node.Block == nil {
		c.report(node.Span, ErrMissingBlock)
	}

	p := c.preludeParser(node)
	p.skip()
	emptyParameters := p.kind(p.pos) == URLToken

	if name, ok := p.callableName(); ok {
		if isReservedFunction(name) {
			p.fail(ErrInvalidPrelude, p.pos-1)
		}

		if emptyParameters || p.parameters() {
			p.expectEnd(ErrInvalidPrelude)
		}
	}

	c.finish(p)

	inner := around
	inner.function, inner.properties, inner.noDeclarations = true, false, false
	c.block(node.Children, inner)
}

func isReservedFunction(name string) bool {
	switch name {
	case "expression", urlWord, andWord, orWord, notWord:
		return true
	default:
		return strings.EqualFold(name, "type") || unvendor(name) == "element"
	}
}

func (c *scssChecker) includeRule(node *Node, around scssContext) {
	p := c.preludeParser(node)
	using := p.includePrelude()
	c.finish(p)

	if using && node.Block == nil && !p.failed {
		c.report(node.Span, ErrMissingBlock)
	}

	inner := around
	inner.contentBlock, inner.properties, inner.noDeclarations = true, false, false
	c.block(node.Children, inner)
}

func (p *scssParser) includePrelude() bool {
	p.skip()

	if p.kind(p.pos) == URLToken {
		return p.urlInclude()
	}

	if _, ok := p.callableName(); !ok {
		return false
	}

	if p.adjacentDelim(p.pos, ".") {
		p.pos++

		if !p.adjacentKind(p.pos, IdentToken) || isPrivate(p.text(p.pos)) {
			return p.fail(ErrInvalidPrelude, p.pos)
		}

		p.pos++
	}

	p.skip()

	if p.kind(p.pos) == OpenParenToken && !p.arguments(false, true) {
		return false
	}

	using := p.scanKeyword("using")
	if using {
		p.parameters()
	}

	p.expectEnd(ErrInvalidPrelude)

	return using
}

func (p *scssParser) urlInclude() bool {
	token := p.tokens[p.pos]
	open := token.Start + strings.IndexByte(p.source[token.Start:token.End], '(')
	tokens, _ := tokenize(p.source, Span{Start: open, End: token.End}, &p.check.dialect)
	child := &scssParser{
		check:    p.check,
		source:   p.source,
		tokens:   splitFunctions(tokens),
		fallback: token.Span,
	}

	if child.arguments(false, true) {
		child.expectEnd(ErrInvalidPrelude)
	}

	p.pos++

	if !p.adopt(child) {
		return false
	}

	using := p.scanKeyword("using")
	if using {
		p.parameters()
	}

	p.expectEnd(ErrInvalidPrelude)

	return using
}

func (c *scssChecker) contentRule(node *Node, _ scssContext) {
	p := c.preludeParser(node)
	p.skip()

	if p.kind(p.pos) == OpenParenToken {
		p.arguments(false, true)
	}

	p.expectEnd(ErrInvalidPrelude)
	c.finish(p)
}

func (c *scssChecker) extendRule(node *Node, _ scssContext) {
	p := c.preludeParser(node)

	for p.pos < len(p.tokens) && !p.failed && !p.isDelim(p.pos, "!") {
		p.rawToken()
	}

	if p.isDelim(p.pos, "!") {
		if !strings.EqualFold(p.flagName(p.pos), "optional") {
			p.failFlag(p.pos)
		}

		p.pos += flagTokens
	}

	p.expectEnd(ErrInvalidPrelude)
	c.finish(p)
}

func (c *scssChecker) atRootRule(node *Node, around scssContext) {
	p := c.preludeParser(node)
	p.skip()

	inner := around
	inner.properties = false

	switch {
	case p.kind(p.pos) == OpenParenToken:
		p.atRootQuery()

		inner.noDeclarations = !around.allowsDeclarations()
	case p.pos >= len(p.tokens):
		inner.noDeclarations = !around.allowsDeclarations()
	default:
		p.raw(true)

		inner.styleRule, inner.noDeclarations = true, false
	}

	c.finish(p)
	c.block(node.Children, inner)
}

func (p *scssParser) atRootQuery() bool {
	p.pos++

	if !p.expression(stopNever, false) {
		return false
	}

	if p.kind(p.pos) == ColonToken {
		p.pos++

		if !p.expression(stopNever, false) {
			return false
		}
	}

	return p.expect(CloseParenToken) && p.expectEnd(ErrInvalidPrelude)
}

func (c *scssChecker) charsetRule(node *Node) {
	p := c.preludeParser(node)
	p.skip()

	if c.name(node) != "@charset" || p.kind(p.pos) != StringToken {
		p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++

	if p.kind(p.pos) == WhitespaceToken {
		p.fail(ErrInvalidPrelude, p.pos-1)
	}

	p.expectEnd(ErrInvalidPrelude)
	c.finish(p)

	if node.Block != nil && !p.failed {
		c.report(node.Span, ErrUnexpectedBlock)
	}
}

func (c *scssChecker) mozDocumentRule(node *Node, around scssContext) {
	p := c.preludeParser(node)

	for !p.failed {
		p.skip()

		if !p.documentFunction() {
			break
		}

		if !p.scanComma() {
			p.expectEnd(ErrInvalidPrelude)

			break
		}
	}

	c.finish(p)
	c.block(node.Children, around)
}

func (p *scssParser) documentFunction() bool {
	index := p.pos

	switch {
	case p.kind(index) == InterpolationToken:
		return p.interpolation()
	case p.kind(index) == URLToken:
		name, _, _ := strings.Cut(p.text(index), "(")
		if name != urlWord && name != urlPrefixWord {
			return p.fail(ErrInvalidPrelude, index)
		}

		p.pos++

		return p.embedded(index)
	case p.adjacentKind(index+1, OpenParenToken) && slices.Contains(
		[]string{urlWord, urlPrefixWord, "domain", "regexp"}, p.text(index),
	):
		p.pos++

		return p.documentArgument(p.text(index) == "regexp")
	default:
		return p.fail(ErrInvalidPrelude, index)
	}
}

func (p *scssParser) documentArgument(regexp bool) bool {
	open := p.pos
	closer := p.matchingParen(open)

	if !regexp && closer < len(p.tokens) &&
		p.isRawURL(p.tokens[open].End, p.tokens[closer].Start) {
		return p.rawArguments(rawOptions{})
	}

	p.pos++

	if !regexp {
		p.skip()
	}

	if p.kind(p.pos) != StringToken || p.kind(p.pos+1) != CloseParenToken {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.pos++
	p.embedded(p.pos - 1)
	p.pos++

	return !p.failed
}

func (p *scssParser) matchingParen(open int) int {
	depth := 0

	for index := open; index < len(p.tokens); index++ {
		switch p.kind(index) {
		case OpenParenToken, OpenSquareToken, OpenCurlyToken,
			InterpolationToken:
			depth++
		case CloseParenToken, CloseSquareToken, CloseCurlyToken:
			depth--
			if depth == 0 {
				return index
			}
		default:
		}
	}

	return len(p.tokens)
}

func (p *scssParser) isRawURL(start, end int) bool {
	text := strings.TrimLeft(p.source[start:end], whitespaceBytes)
	start = end - len(text)

	for index := 0; index < len(text); index++ {
		switch char := text[index]; {
		case char == '\\':
			index++
		case strings.HasPrefix(text[index:], "#{"):
			tokens, _ := p.check.interpolations.tokens(start+index, end)
			index = tokens[len(tokens)-1].End - start - 1
		case strings.IndexByte(whitespaceBytes, char) >= 0:
			return strings.TrimLeft(text[index:], whitespaceBytes) == ""
		case !isURLByte(char):
			return false
		default:
		}
	}

	return true
}

func isURLByte(char byte) bool {
	return char == '!' || char == '%' || char == '&' || char == '#' ||
		'*' <= char && char <= '~' || char >= utf8.RuneSelf
}
