package estilo

import (
	"strings"
	"unicode/utf8"
)

type identifier struct {
	plain         string
	interpolation bool
	pieces        int
}

func (p *scssParser) number() bool {
	index := p.pos
	text := p.text(index)

	if p.kind(index) == DimensionToken && p.malformedExponent(index) {
		return p.fail(ErrInvalidExpression, index)
	}

	p.pos++

	if (text[0] == '+' || text[0] == '-') && p.adjacentDelim(p.pos, ".") {
		return p.fail(ErrInvalidExpression, p.pos)
	}

	return true
}

func (p *scssParser) malformedExponent(index int) bool {
	text := p.text(index)
	unit := text[numberLength(text):]

	if strings.HasPrefix(unit, "e-") || strings.HasPrefix(unit, "E-") {
		return true
	}

	return (unit == "e" || unit == "E") && p.adjacent(index+1) &&
		strings.HasPrefix(p.text(index+1), "+")
}

func numberLength(text string) int {
	index := 0
	if text[0] == '+' || text[0] == '-' {
		index++
	}

	index = digitsEnd(text, index)

	if index+1 < len(text) && text[index] == '.' && isDigit(text[index+1]) {
		index = digitsEnd(text, index+1)
	}

	return exponentEnd(text, index)
}

func exponentEnd(text string, index int) int {
	if index+1 >= len(text) || text[index]|asciiCaseBit != 'e' {
		return index
	}

	exponent := index + 1
	if text[exponent] == '+' || text[exponent] == '-' {
		exponent++
	}

	if exponent >= len(text) || !isDigit(text[exponent]) {
		return index
	}

	return digitsEnd(text, exponent)
}

func digitsEnd(text string, index int) int {
	for index < len(text) && isDigit(text[index]) {
		index++
	}

	return index
}

func (p *scssParser) hash() bool {
	index := p.pos
	name := p.text(index)[len("#"):]

	if isDigit(name[0]) && !isHexColor(name) || p.malformedHashName(index, name) {
		return p.fail(ErrInvalidExpression, index)
	}

	p.pos++

	if !isDigit(name[0]) {
		p.identifierRest(&identifier{pieces: 1})
	}

	return !p.failed
}

func isHexColor(name string) bool {
	digits := 0
	for digits < len(name) && isHexDigit(name[digits]) {
		digits++
	}

	return digits >= minHexDigits && digits != 5 && digits != 7
}

func (p *scssParser) malformedHashName(index int, name string) bool {
	if name[0] != '-' {
		return false
	}

	if len(name) == 1 {
		return !p.adjacentKind(index+1, InterpolationToken)
	}

	return isDigit(name[1])
}

func (p *scssParser) startsUnicodeRange(index int) bool {
	text := p.text(index)

	return (text == "u" || text == "U") && p.adjacent(index+1) &&
		strings.HasPrefix(p.text(index+1), "+")
}

func (p *scssParser) unicodeRange() bool {
	index := p.pos
	offset := p.tokens[index+1].Start + len("+")

	end, ok := unicodeRangeEnd(p.source, offset)
	if !ok {
		return p.fail(ErrInvalidExpression, index)
	}

	for p.pos < len(p.tokens) && p.tokens[p.pos].Start < end {
		p.pos++
	}

	return true
}

func unicodeRangeEnd(source string, offset int) (int, bool) {
	end := hexEnd(source, offset)
	question := end

	for question < len(source) && source[question] == '?' {
		question++
	}

	digits := question - offset
	if digits == 0 || digits > maxRangeDigits {
		return question, false
	}

	if question > end {
		return question, true
	}

	if end < len(source) && source[end] == '-' {
		second := hexEnd(source, end+1)
		if second == end+1 || second-end-1 > maxRangeDigits {
			return second, false
		}

		end = second
	}

	return end, !continuesIdentifier(source, end)
}

func hexEnd(source string, offset int) int {
	for offset < len(source) && isHexDigit(source[offset]) {
		offset++
	}

	return offset
}

func continuesIdentifier(source string, offset int) bool {
	if offset >= len(source) {
		return false
	}

	char := source[offset]

	return char == '_' || char == '-' || char == '\\' || char >= utf8.RuneSelf ||
		isDigit(char) || isLetter(char) ||
		strings.HasPrefix(source[offset:], "#{")
}

func (p *scssParser) interpolatedIdentifier() (identifier, bool) {
	p.skip()

	index := p.pos
	found := identifier{pieces: 1}

	switch {
	case p.kind(index) == IdentToken:
		found.plain = p.text(index)
		p.pos++
	case p.kind(index) == InterpolationToken:
		found.interpolation = true
		if !p.interpolation() {
			return found, false
		}
	case p.isDelim(index, "-") && p.adjacentKind(index+1, InterpolationToken),
		p.isNonASCIIDelim(index):
		p.pos++
	default:
		return found, p.fail(ErrInvalidExpression, index)
	}

	p.identifierRest(&found)

	return found, !p.failed
}

func (p *scssParser) identifierRest(found *identifier) {
	for !p.failed && p.adjacent(p.pos) {
		index := p.pos

		switch kind := p.kind(index); {
		case kind == InterpolationToken:
			found.interpolation = true
			p.interpolation()
		case kind == IdentToken, p.isDelim(index, "-"), p.isNonASCIIDelim(index),
			(kind == NumberToken || kind == DimensionToken) &&
				!strings.ContainsAny(p.text(index), ".+"):
			p.pos++
		default:
			return
		}

		found.plain = ""
		found.pieces++
	}
}

func (p *scssParser) identifierLike() bool {
	start := p.pos

	found, ok := p.interpolatedIdentifier()
	if !ok {
		return false
	}

	if found.pieces > 1 || found.plain == "" {
		return p.afterIdentifier(found, "")
	}

	return p.plainIdentifier(found, start)
}

func (p *scssParser) plainIdentifier(found identifier, start int) bool {
	plain := Unescape(found.plain)
	lower := strings.ToLower(plain)
	paren := p.adjacentKind(p.pos, OpenParenToken)

	switch {
	case lower == "if" && paren:
		return p.ifFunction(plain == "if")
	case plain == notWord:
		return p.single()
	case isNullHack(found.plain, plain), !paren && isLiteral(plain, lower):
		return true
	case isSpecialFunction(lower, paren):
		return p.rawArguments(rawOptions{})
	case unvendor(lower) == "progid" && p.adjacentKind(p.pos, ColonToken):
		return p.progid(start)
	default:
		return p.afterIdentifier(found, lower)
	}
}

func isNullHack(raw, plain string) bool {
	return plain == "\uFFFD" && strings.HasPrefix(raw, `\0`)
}

func isLiteral(plain, lower string) bool {
	return plain == "true" || plain == "false" || plain == "null" || isColorName(lower)
}

func isSpecialFunction(lower string, paren bool) bool {
	if !paren {
		return false
	}

	name := unvendor(lower)
	vendored := name != lower

	switch name {
	case "type":
		return !vendored
	case "calc":
		return vendored
	case "expression", "element":
		return true
	default:
		return false
	}
}

func (p *scssParser) afterIdentifier(found identifier, lower string) bool {
	index := p.pos

	switch {
	case p.adjacentDelim(index, "."):
		if p.adjacentDelim(index+1, ".") {
			return true
		}

		if found.plain == "" {
			return p.fail(ErrInvalidExpression, index)
		}

		p.pos++

		return p.namespaced()
	case p.adjacent(index) && p.kind(index) == NumberToken && p.text(index)[0] == '.':
		return p.fail(ErrInvalidExpression, index)
	case p.adjacentKind(index, OpenParenToken):
		return p.arguments(lower == varWord, false)
	default:
		return true
	}
}

func (p *scssParser) namespaced() bool {
	index := p.pos

	switch {
	case p.adjacentKind(index, VariableToken):
		if isPrivate(p.text(index)[len("$"):]) {
			return p.fail(ErrInvalidExpression, index)
		}

		p.pos++

		return true
	case p.adjacentKind(index, IdentToken):
		if isPrivate(p.text(index)) || !p.adjacentKind(index+1, OpenParenToken) {
			return p.fail(ErrInvalidExpression, index)
		}

		p.pos++

		return p.arguments(false, false)
	default:
		return p.fail(ErrInvalidExpression, index)
	}
}

func (p *scssParser) progid(start int) bool {
	offset := p.tokens[p.pos].End
	for offset < len(p.source) && (isLetter(p.source[offset]) || p.source[offset] == '.') {
		offset++
	}

	for p.pos < len(p.tokens) && p.tokens[p.pos].Start < offset {
		p.pos++
	}

	if p.kind(p.pos) != OpenParenToken || p.tokens[p.pos].Start != offset {
		return p.fail(ErrInvalidExpression, start)
	}

	return p.rawArguments(rawOptions{})
}

func (p *scssParser) rawArguments(options rawOptions) bool {
	p.pos++
	p.rawValue(options)

	return p.expect(CloseParenToken)
}

type rawOptions struct {
	semicolons bool
	noColons   bool
}

func (p *scssParser) rawValue(options rawOptions) bool {
	depth, found := 0, false

	for !p.failed && p.pos < len(p.tokens) {
		index := p.pos

		if depth == 0 && p.endsRaw(index, options) {
			break
		}

		switch p.rawToken() {
		case OpenParenToken, OpenSquareToken, OpenCurlyToken:
			depth++
		case CloseParenToken, CloseSquareToken, CloseCurlyToken:
			depth--
		default:
		}

		found = found || p.kind(index) != LineCommentToken
	}

	return found
}

func (p *scssParser) endsRaw(index int, options rawOptions) bool {
	switch p.kind(index) {
	case CloseParenToken, CloseSquareToken, CloseCurlyToken:
		return true
	case SemicolonToken:
		return !options.semicolons
	case ColonToken:
		return options.noColons
	default:
		return false
	}
}
