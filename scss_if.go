package estilo

import (
	"strings"
)

type condition struct {
	substitution bool
	sass         bool
}

type booleanOperator uint8

const (
	noOperator booleanOperator = iota
	andOperator
	orOperator
)

func (p *scssParser) ifFunction(legacy bool) bool {
	key := ifCall{paren: p.tokens[p.pos].Start, legacy: legacy}
	if parsed, ok := p.check.ifCalls[key]; ok && !p.failed {
		p.restore(parsed)

		return !p.failed
	}

	p.ifCall(legacy)

	if p.check.legacyIfs == 0 {
		return !p.failed
	}

	if p.check.ifCalls == nil {
		p.check.ifCalls = map[ifCall]parserState{}
	}

	p.check.ifCalls[key] = p.save()

	return !p.failed
}

func (p *scssParser) ifCall(legacy bool) {
	if !legacy {
		p.cssIf()

		return
	}

	saved := p.save()
	p.check.legacyIfs++
	parsed := p.arguments(false, false)
	p.check.legacyIfs--

	if parsed || p.atEnd {
		return
	}

	p.restore(saved)
	p.cssIf()
}

func (p *scssParser) cssIf() {
	p.pos++
	p.skip()

	for !p.failed && p.kind(p.pos) != CloseParenToken {
		if !p.scanKeyword("else") {
			p.ifCondition()
		}

		if !p.expect(ColonToken) || !p.expression(stopNever, false) {
			return
		}

		p.skip()

		if p.kind(p.pos) != SemicolonToken {
			break
		}

		p.pos++
		p.skip()
	}

	p.expect(CloseParenToken)
}

func (p *scssParser) ifCondition() condition {
	if !p.descend() {
		return condition{}
	}

	defer p.ascend()

	p.skip()

	if p.keyword(p.pos, notWord) {
		if !p.spacedOperator() {
			return condition{}
		}

		return condition{sass: p.ifGroup().sass}
	}

	last := p.ifGroup()
	sass, operator := last.sass, noOperator

	for !p.failed {
		p.skip()

		next, ok := p.ifOperator(&operator)
		if !ok || p.failed {
			break
		}

		last = next
		sass = sass || next.sass
	}

	if raw, found := p.rawTransition(sass, operator, last); found {
		return raw
	}

	if operator == noOperator {
		return last
	}

	return condition{sass: sass}
}

func (p *scssParser) rawTransition(
	sass bool,
	operator booleanOperator,
	last condition,
) (condition, bool) {
	if p.failed {
		return condition{}, false
	}

	if p.continuesRaw(last) {
		next := p.ifGroup()

		return p.rawCondition(sass || next.sass, operator, next), true
	}

	if substitution, found := p.arbitrarySubstitution(); found {
		return p.rawCondition(sass, operator, substitution), true
	}

	return condition{}, false
}

func (p *scssParser) ifOperator(operator *booleanOperator) (condition, bool) {
	switch {
	case *operator != orOperator && p.keyword(p.pos, andWord):
		*operator = andOperator
	case *operator != andOperator && p.keyword(p.pos, orWord):
		*operator = orOperator
	default:
		return condition{}, false
	}

	if !p.spacedOperator() {
		return condition{}, false
	}

	return p.ifGroup(), !p.failed
}

func (p *scssParser) spacedOperator() bool {
	p.pos++

	if p.adjacentKind(p.pos, OpenParenToken) {
		return p.fail(ErrInvalidExpression, p.pos-1)
	}

	p.skip()

	return true
}

func (p *scssParser) continuesRaw(last condition) bool {
	kind := p.kind(p.pos)

	return last.substitution && kind != endOfTokens && kind != CloseParenToken &&
		kind != ColonToken
}

func (p *scssParser) rawCondition(sass bool, operator booleanOperator, last condition) condition {
	if sass {
		p.fail(ErrInvalidExpression, p.pos)

		return condition{}
	}

	for !p.failed {
		p.skip()

		next, ok := p.ifOperator(&operator)
		joined := ok && operator == andOperator

		if !ok && !p.failed {
			next, ok = p.rawContinuation(last)
		}

		if !ok || p.failed {
			break
		}

		if next.sass {
			p.fail(ErrInvalidExpression, p.pos)

			break
		}

		if !joined {
			last = next
		}
	}

	return condition{substitution: true}
}

func (p *scssParser) rawContinuation(last condition) (condition, bool) {
	if p.continuesRaw(last) {
		return p.ifGroup(), true
	}

	return p.arbitrarySubstitution()
}

func (p *scssParser) arbitrarySubstitution() (condition, bool) {
	index := p.pos

	if p.kind(index) == InterpolationToken {
		p.interpolation()

		return condition{substitution: true}, true
	}

	if p.kind(index) != IdentToken || !p.adjacentKind(index+1, OpenParenToken) ||
		!isSubstitution(strings.ToLower(p.text(index))) {
		return condition{}, false
	}

	p.pos++

	return condition{substitution: true}, p.rawArguments(rawOptions{semicolons: true})
}

func (p *scssParser) ifGroup() condition {
	p.skip()

	index := p.pos

	switch {
	case p.kind(index) == OpenParenToken:
		p.pos++

		inner := p.ifCondition()
		p.expect(CloseParenToken)

		return condition{sass: inner.sass}
	case p.kind(index) == IdentToken && p.text(index) == "sass":
		p.pos++

		if p.kind(p.pos) != OpenParenToken {
			p.fail(ErrInvalidExpression, p.pos)

			return condition{}
		}

		p.pos++
		p.expression(stopNever, false)
		p.expect(CloseParenToken)

		return condition{sass: true}
	default:
		return p.ifFunctionGroup()
	}
}

func (p *scssParser) ifFunctionGroup() condition {
	start := p.pos

	found, ok := p.interpolatedIdentifier()
	if !ok {
		return condition{}
	}

	paren := p.adjacentKind(p.pos, OpenParenToken)
	if found.interpolation && found.pieces == 1 && !paren {
		return condition{substitution: true}
	}

	lower := strings.ToLower(found.plain)
	if !paren || isBooleanWord(lower) {
		p.fail(ErrInvalidExpression, max(start, p.pos-1))

		return condition{}
	}

	p.rawArguments(rawOptions{semicolons: true})

	return condition{substitution: isSubstitution(lower)}
}

func isBooleanWord(lower string) bool {
	return lower == andWord || lower == orWord || lower == notWord
}

func isSubstitution(lower string) bool {
	return lower == "if" || lower == varWord || lower == "attr" || strings.HasPrefix(lower, "--")
}
