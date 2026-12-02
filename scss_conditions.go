package estilo

import (
	"strings"
)

func (c *scssChecker) mediaRule(node *Node, around scssContext) {
	p := c.preludeParser(node)
	p.mediaQueryList()
	p.expectEnd(ErrInvalidPrelude)
	c.finish(p)
	c.block(node.Children, around)
}

func (p *scssParser) expectWhitespace() bool {
	if p.pos >= len(p.tokens) || !isTrivia(p.kind(p.pos)) {
		return p.fail(ErrInvalidPrelude, p.pos)
	}

	p.skip()

	return true
}

func (p *scssParser) mediaQueryList() {
	for !p.failed {
		p.skip()
		p.mediaQuery()

		if !p.scanComma() {
			break
		}
	}
}

func (p *scssParser) mediaQuery() {
	if p.kind(p.pos) == OpenParenToken {
		p.mediaInParens()
		p.mediaLogic()

		return
	}

	first, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if strings.EqualFold(first.plain, notWord) {
		if !p.expectWhitespace() {
			return
		}

		if !p.startsInterpolatedIdentifier(p.pos) {
			p.mediaOrInterpolation()

			return
		}
	}

	p.skip()

	if !p.startsInterpolatedIdentifier(p.pos) {
		return
	}

	p.mediaType()
}

func (p *scssParser) mediaType() {
	second, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if !strings.EqualFold(second.plain, andWord) && !p.scanKeyword(andWord) {
		return
	}

	if !p.expectWhitespace() {
		return
	}

	if p.keyword(p.pos, notWord) {
		p.pos++

		if p.expectWhitespace() {
			p.mediaOrInterpolation()
		}

		return
	}

	p.mediaSequence(andWord)
}

func (p *scssParser) mediaLogic() {
	switch {
	case p.scanKeyword(andWord):
		if p.expectWhitespace() {
			p.mediaSequence(andWord)
		}
	case p.scanKeyword(orWord):
		if p.expectWhitespace() {
			p.mediaSequence(orWord)
		}
	default:
	}
}

func (p *scssParser) mediaSequence(operator string) {
	for !p.failed {
		p.mediaOrInterpolation()

		if !p.scanKeyword(operator) {
			return
		}

		p.expectWhitespace()
	}
}

func (p *scssParser) mediaOrInterpolation() {
	p.skip()

	if p.kind(p.pos) == InterpolationToken {
		p.interpolation()

		return
	}

	p.mediaInParens()
}

func (p *scssParser) mediaInParens() {
	if !p.descend() {
		return
	}

	defer p.ascend()

	p.skip()

	if p.kind(p.pos) != OpenParenToken {
		p.fail(ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++
	p.skip()

	switch {
	case p.kind(p.pos) == OpenParenToken:
		p.mediaInParens()
		p.mediaLogic()
	case p.keyword(p.pos, notWord):
		p.pos++

		if p.expectWhitespace() {
			p.mediaOrInterpolation()
		}
	default:
		p.mediaFeature()
	}

	p.expect(CloseParenToken)
}

func (p *scssParser) mediaFeature() {
	if !p.expression(stopComparison, false) {
		return
	}

	if p.kind(p.pos) == ColonToken {
		p.pos++
		p.expression(stopNever, false)

		return
	}

	first := p.comparison()
	if first == "" || !p.expression(stopComparison, false) {
		return
	}

	if first != "=" && p.isDelim(p.pos, first) {
		p.comparison()
		p.expression(stopComparison, false)
	}
}

func (p *scssParser) comparison() string {
	operator := p.text(p.pos)
	if !p.isDelim(p.pos, "<") && !p.isDelim(p.pos, ">") && !p.isDelim(p.pos, "=") {
		return ""
	}

	p.pos++

	if operator != "=" && p.adjacentDelim(p.pos, "=") {
		p.pos++
	}

	return operator
}

func (c *scssChecker) supportsRule(node *Node, around scssContext) {
	p := c.preludeParser(node)
	p.supportsCondition()
	p.expectEnd(ErrInvalidPrelude)
	c.finish(p)
	c.block(node.Children, around)
}

func (p *scssParser) supportsCondition() {
	if p.scanKeyword(notWord) {
		p.supportsInParens()

		return
	}

	p.supportsInParens()

	operator := ""

	for !p.failed {
		p.skip()

		if p.kind(p.pos) != IdentToken {
			return
		}

		word := strings.ToLower(p.text(p.pos))
		if operator == "" && word == orWord {
			operator = word
		} else if operator == "" {
			operator = andWord
		}

		if word != operator {
			p.fail(ErrInvalidPrelude, p.pos)

			return
		}

		p.pos++
		p.supportsInParens()
	}
}

func (p *scssParser) supportsInParens() {
	if !p.descend() {
		return
	}

	defer p.ascend()

	p.skip()

	if p.kind(p.pos) == URLToken {
		p.pos++
		p.embedded(p.pos - 1)

		return
	}

	if p.startsInterpolatedIdentifier(p.pos) {
		p.supportsFunction()

		return
	}

	if p.kind(p.pos) != OpenParenToken {
		p.fail(ErrInvalidPrelude, p.pos)

		return
	}

	p.pos++
	p.skip()

	switch {
	case p.scanKeyword(notWord):
		p.supportsInParens()
	case p.kind(p.pos) == OpenParenToken:
		p.supportsCondition()
	default:
		p.supportsDeclaration()
	}

	p.expect(CloseParenToken)
}

func (p *scssParser) supportsFunction() {
	start := p.pos

	found, ok := p.interpolatedIdentifier()
	if !ok {
		return
	}

	if strings.EqualFold(found.plain, notWord) {
		p.fail(ErrInvalidPrelude, start)

		return
	}

	if p.adjacentKind(p.pos, OpenParenToken) {
		p.rawArguments(rawOptions{semicolons: true})

		return
	}

	if !found.interpolation || found.pieces > 1 {
		p.fail(ErrInvalidPrelude, start)
	}
}

func (p *scssParser) supportsDeclaration() {
	start := p.save()
	nameStart := p.next(p.pos)

	if p.expression(stopNever, false) && p.kind(p.pos) == ColonToken {
		p.pos++
		p.supportsValue(nameStart)

		return
	}

	failure := p.save()
	p.restore(start)

	if !p.supportsAnything() {
		return
	}

	p.rawValue(rawOptions{semicolons: true, noColons: true})

	if p.kind(p.pos) == ColonToken {
		p.restore(failure)

		if !p.failed {
			p.fail(ErrInvalidPrelude, p.pos)
		}
	}
}

func (p *scssParser) supportsAnything() bool {
	p.skip()

	if p.kind(p.pos) == URLToken {
		p.pos++

		return p.embedded(p.pos - 1)
	}

	found, ok := p.interpolatedIdentifier()

	return ok && (!found.interpolation || found.pieces != 1 || !p.supportsOperation())
}

func (p *scssParser) supportsValue(nameStart int) {
	if p.kind(nameStart) == IdentToken &&
		strings.HasPrefix(p.text(nameStart), "--") && p.next(nameStart+1) == p.pos-1 {
		if !p.rawValue(rawOptions{}) {
			p.fail(ErrInvalidPrelude, p.pos)
		}

		return
	}

	p.expression(stopNever, false)
}

func (p *scssParser) supportsOperation() bool {
	saved := p.save()
	operator := ""

	for !p.failed {
		p.skip()

		word := strings.ToLower(p.text(p.pos))
		if p.kind(p.pos) != IdentToken || operator == "" && word != andWord && word != orWord {
			break
		}

		if operator == "" {
			operator = word
		}

		if word != operator {
			p.fail(ErrInvalidPrelude, p.pos)

			return true
		}

		p.pos++
		p.supportsInParens()
	}

	if operator == "" {
		p.restore(saved)

		return false
	}

	return true
}

func (p *scssParser) importSupports() {
	p.skip()

	switch {
	case p.scanKeyword(notWord):
		p.supportsInParens()
	case p.kind(p.pos) == OpenParenToken:
		p.supportsCondition()
	case p.startsInterpolatedIdentifier(p.pos) && p.importSupportsFunction():
	default:
		nameStart := p.next(p.pos)
		if p.expression(stopNever, false) && p.expect(ColonToken) {
			p.supportsValue(nameStart)
		}
	}
}

func (p *scssParser) importSupportsFunction() bool {
	saved := p.save()

	if _, ok := p.interpolatedIdentifier(); !ok || !p.adjacentKind(p.pos, OpenParenToken) {
		p.restore(saved)

		return false
	}

	p.rawArguments(rawOptions{semicolons: true})

	return true
}
