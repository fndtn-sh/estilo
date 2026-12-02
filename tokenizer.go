package estilo

import (
	"slices"
	"strings"
	"unicode/utf8"
)

const byteOrderMark = '\uFEFF'

const (
	bytesPerToken = 3
	asciiCaseBit  = 0x20
)

type tokenizer struct {
	source              string
	tokens              []Token
	errors              []Error
	scans               []scan
	scanned             map[int]int
	sinks               []int
	pos                 int
	nesting             int
	lineComments        bool
	interpolation       bool
	stringInterpolation bool
	variables           bool
	urlFunctions        bool
	trailingEscapes     bool
	quiet               bool
	raw                 bool
	tooDeep             bool
}

func tokenize(source string, within Span, dialect *Dialect) ([]Token, []Error) {
	start := within.Start
	if strings.HasPrefix(source[start:within.End], string(byteOrderMark)) {
		start += len(string(byteOrderMark))
	}

	t := newTokenizer(dialect)
	t.source = source[:within.End]
	t.tokens = make([]Token, 0, (within.End-start)/bytesPerToken)
	t.pos = start
	t.consumeAll(dialect.atRules)
	slices.SortStableFunc(t.errors, func(left, right Error) int { return left.Start - right.Start })

	return t.tokens, t.errors
}

func newTokenizer(dialect *Dialect) tokenizer {
	return tokenizer{
		lineComments:        dialect.LineComments,
		interpolation:       dialect.Interpolation,
		stringInterpolation: dialect.Interpolation,
		variables:           dialect.Variables,
		urlFunctions:        dialect.URLFunctions,
		trailingEscapes:     dialect.TrailingEscapes,
	}
}

func (t *tokenizer) consumeAll(atRules func(name string) atRule) {
	if t.lineComments || t.interpolation {
		t.tokenizeStatements(atRules)

		return
	}

	for t.pos < len(t.source) {
		t.appendToken()
	}
}

func (t *tokenizer) appendToken() Token {
	start := t.pos
	kind := t.consumeToken()
	token := Token{Span: Span{Start: start, End: t.pos}, Kind: kind}
	t.tokens = append(t.tokens, token)

	return token
}

func (t *tokenizer) consumeToken() TokenKind {
	first, size := codePointAt(t.source, t.pos)

	switch {
	case isWhitespace(first):
		t.pos = t.whitespaceEnd(t.pos)

		return WhitespaceToken
	case isDigit(first):
		return t.consumeNumeric()
	case isIdentStart(first):
		return t.consumeIdentLike()
	case first >= utf8.RuneSelf:
		t.pos += size

		return DelimToken
	}

	return t.consumePunctuation(t.source[t.pos])
}

func (t *tokenizer) consumePunctuation(first byte) TokenKind {
	switch first {
	case '"', '\'':
		return t.consumeString(first)
	case '#':
		return t.consumeHash()
	case '+', '.':
		return t.consumeSignOrFullStop()
	case '-':
		return t.consumeHyphen()
	case '/':
		return t.consumeSolidus()
	case '<':
		return t.consumeLessThan()
	case '@':
		return t.consumeCommercialAt()
	case '\\':
		return t.consumeReverseSolidus()
	case '$':
		return t.consumeDollar()
	}

	t.pos++

	return punctuationKind(first)
}

func punctuationKind(char byte) TokenKind {
	switch char {
	case '(':
		return OpenParenToken
	case ')':
		return CloseParenToken
	case '[':
		return OpenSquareToken
	case ']':
		return CloseSquareToken
	case '{':
		return OpenCurlyToken
	case '}':
		return CloseCurlyToken
	case ',':
		return CommaToken
	case ':':
		return ColonToken
	case ';':
		return SemicolonToken
	}

	return DelimToken
}

func (t *tokenizer) consumeDelim() TokenKind {
	_, size := codePointAt(t.source, t.pos)
	t.pos += size

	return DelimToken
}

func (t *tokenizer) consumeHash() TokenKind {
	if t.interpolation && t.byteAt(t.pos+1) == '{' {
		t.pos += len("#{")

		return InterpolationToken
	}

	if !isIdent(t.codePoint(t.pos+1)) && !t.startsEscape(t.pos+1) {
		return t.consumeDelim()
	}

	t.pos = t.identSequenceEnd(t.pos + 1)

	return HashToken
}

func (t *tokenizer) consumeSignOrFullStop() TokenKind {
	if !t.startsNumber(t.pos) {
		return t.consumeDelim()
	}

	return t.consumeNumeric()
}

func (t *tokenizer) consumeHyphen() TokenKind {
	switch {
	case t.startsNumber(t.pos):
		return t.consumeNumeric()
	case strings.HasPrefix(t.source[t.pos:], "-->"):
		t.pos += len("-->")

		return CDCToken
	case t.startsIdent(t.pos):
		return t.consumeIdentLike()
	}

	return t.consumeDelim()
}

func (t *tokenizer) consumeSolidus() TokenKind {
	if t.lineComments && !t.raw && t.byteAt(t.pos+1) == '/' {
		t.pos = t.lineEnd(t.pos)

		return LineCommentToken
	}

	if t.byteAt(t.pos+1) != '*' {
		return t.consumeDelim()
	}

	length := strings.Index(t.source[t.pos+len("/*"):], "*/")
	if length < 0 {
		t.report(ErrUnclosedComment, t.pos, len(t.source))
		t.pos = len(t.source)

		return CommentToken
	}

	t.pos += len("/*") + length + len("*/")

	return CommentToken
}

func (t *tokenizer) consumeLessThan() TokenKind {
	if !strings.HasPrefix(t.source[t.pos:], "<!--") {
		return t.consumeDelim()
	}

	t.pos += len("<!--")

	return CDOToken
}

func (t *tokenizer) consumeCommercialAt() TokenKind {
	if !t.startsIdent(t.pos + 1) {
		return t.consumeDelim()
	}

	t.pos = t.identSequenceEnd(t.pos + 1)

	return AtKeywordToken
}

func (t *tokenizer) consumeDollar() TokenKind {
	if !t.variables || !t.startsIdent(t.pos+1) {
		return t.consumeDelim()
	}

	t.pos = t.identSequenceEnd(t.pos + 1)

	return VariableToken
}

func (t *tokenizer) consumeReverseSolidus() TokenKind {
	if t.startsEscape(t.pos) {
		return t.consumeIdentLike()
	}

	t.report(ErrInvalidEscape, t.pos, t.pos+1)

	return t.consumeDelim()
}

func (t *tokenizer) consumeNumeric() TokenKind {
	end := t.numberEnd(t.pos)

	switch {
	case t.startsIdent(end):
		t.pos = t.identSequenceEnd(end)

		return DimensionToken
	case t.byteAt(end) == '%':
		t.pos = end + 1

		return PercentageToken
	}

	t.pos = end

	return NumberToken
}

func (t *tokenizer) consumeIdentLike() TokenKind {
	start := t.pos
	t.pos = t.identSequenceEnd(start)

	if t.byteAt(t.pos) != '(' {
		return IdentToken
	}

	t.pos++

	if !t.isURLName(t.source[start : t.pos-1]) {
		return FunctionToken
	}

	if quote := t.byteAt(t.whitespaceEnd(t.pos)); quote == '"' || quote == '\'' {
		return FunctionToken
	}

	return t.consumeURL(start)
}

func (t *tokenizer) consumeURL(start int) TokenKind {
	reported, tooDeep := t.reported(), t.tooDeep

	kind := t.consumeURLContents(start)
	if kind != FunctionToken {
		return kind
	}

	t.tooDeep = tooDeep
	t.dropReportedFrom(reported)

	return FunctionToken
}

func (t *tokenizer) consumeURLContents(start int) TokenKind {
	index := t.whitespaceEnd(t.pos)

	for index < len(t.source) {
		char := t.source[index]

		switch {
		case char == ')':
			t.pos = index + 1

			return URLToken
		case isWhitespaceByte(char):
			return t.consumeURLAfterWhitespace(start, index)
		case t.interpolation && t.startsInterpolation(index):
			index, _ = t.interpolationEnd(index, true)
		case t.isBadURLChar(index):
			return t.consumeBadURL(start, index)
		case char == '\\':
			index = t.escapeEnd(index)
		default:
			index++
		}
	}

	return t.unclosedURL(start)
}

func (t *tokenizer) isBadURLChar(index int) bool {
	char := t.source[index]

	return isBadURLByte(char) || char == '\\' && !t.startsEscape(index) ||
		t.urlFunctions && char == '$'
}

func (t *tokenizer) consumeURLAfterWhitespace(start, index int) TokenKind {
	index = t.whitespaceEnd(index)

	if index == len(t.source) {
		return t.unclosedURL(start)
	}

	if t.source[index] == ')' {
		t.pos = index + 1

		return URLToken
	}

	return t.consumeBadURL(start, index)
}

func (t *tokenizer) unclosedURL(start int) TokenKind {
	if t.urlFunctions {
		return FunctionToken
	}

	t.report(ErrUnclosedURL, start, len(t.source))
	t.pos = len(t.source)

	return URLToken
}

func (t *tokenizer) consumeBadURL(start, index int) TokenKind {
	if t.urlFunctions {
		return FunctionToken
	}

	end := t.badURLRemnantsEnd(index)
	t.report(ErrBadURL, start, end)
	t.pos = end

	return BadURLToken
}

func (t *tokenizer) badURLRemnantsEnd(index int) int {
	for index < len(t.source) {
		switch {
		case t.source[index] == ')':
			return index + 1
		case t.startsEscape(index):
			index = t.escapeEnd(index)
		default:
			index++
		}
	}

	return index
}

func (t *tokenizer) consumeString(quote byte) TokenKind {
	start := t.pos

	for index := start + 1; index < len(t.source); {
		char := t.source[index]

		switch {
		case char == quote:
			t.pos = index + 1

			return StringToken
		case isNewlineByte(char):
			t.report(ErrBadString, start, index)
			t.pos = index

			return BadStringToken
		case char == '\\' && index+1 < len(t.source):
			_, index = decodeEscape(t.source, index)
		case t.stringInterpolation && t.startsInterpolation(index):
			end, closed := t.interpolationEnd(index, true)
			if !closed {
				t.pos = end

				return StringToken
			}

			index = end
		default:
			index++
		}
	}

	t.report(ErrUnclosedString, start, len(t.source))
	t.pos = len(t.source)

	return StringToken
}

func (t *tokenizer) lineEnd(index int) int {
	for index < len(t.source) && !isNewlineByte(t.source[index]) {
		index++
	}

	return index
}

func (t *tokenizer) identSequenceEnd(index int) int {
	for index < len(t.source) {
		char := t.source[index]

		if char < utf8.RuneSelf && (char == 0 || isIdent(rune(char))) {
			index++

			continue
		}

		if t.startsEscape(index) {
			index = t.escapeEnd(index)

			continue
		}

		codePoint, size := codePointAt(t.source, index)
		if !isNonASCIIIdent(codePoint) {
			return index
		}

		index += size
	}

	return index
}

func (t *tokenizer) escapeEnd(index int) int {
	if index+1 == len(t.source) && !t.trailingEscapes {
		t.report(ErrUnclosedEscape, index, index+1)
	}

	_, end := decodeEscape(t.source, index)

	return end
}

func (t *tokenizer) numberEnd(index int) int {
	if sign := t.byteAt(index); sign == '+' || sign == '-' {
		index++
	}

	index = t.digitsEnd(index)

	if t.byteAt(index) == '.' && isDigit(t.byteAt(index+1)) {
		index = t.digitsEnd(index + 1)
	}

	if t.byteAt(index)|asciiCaseBit != 'e' {
		return index
	}

	exponent := index + 1
	if sign := t.byteAt(exponent); sign == '+' || sign == '-' {
		exponent++
	}

	if !isDigit(t.byteAt(exponent)) {
		return index
	}

	return t.digitsEnd(exponent)
}

func (t *tokenizer) digitsEnd(index int) int {
	for index < len(t.source) && isDigit(t.source[index]) {
		index++
	}

	return index
}

func (t *tokenizer) whitespaceEnd(index int) int {
	for index < len(t.source) && isWhitespaceByte(t.source[index]) {
		index++
	}

	return index
}

func (t *tokenizer) startsNumber(index int) bool {
	first := t.byteAt(index)
	if first == '+' || first == '-' {
		index++
		first = t.byteAt(index)
	}

	if first == '.' {
		first = t.byteAt(index + 1)
	}

	return isDigit(first)
}

func (t *tokenizer) startsIdent(index int) bool {
	switch first := t.codePoint(index); first {
	case '-':
		second := t.codePoint(index + 1)

		return second == '-' || isIdentStart(second) || t.startsEscape(index+1)
	case '\\':
		return t.startsEscape(index)
	default:
		return isIdentStart(first)
	}
}

func (t *tokenizer) startsEscape(index int) bool {
	return t.byteAt(index) == '\\' && !isNewlineByte(t.byteAt(index+1))
}

func (t *tokenizer) byteAt(index int) byte {
	if index >= len(t.source) {
		return 0
	}

	return t.source[index]
}

func (t *tokenizer) codePoint(index int) rune {
	if index >= len(t.source) {
		return -1
	}

	codePoint, _ := codePointAt(t.source, index)

	return codePoint
}

func (t *tokenizer) isURLName(name string) bool {
	if isURLName(name) {
		return true
	}

	if !t.urlFunctions {
		return false
	}

	name = Unescape(name)
	if equalFoldASCII(name, "url-prefix") {
		return true
	}

	unvendored := unvendor(name)

	return unvendored != name && equalFoldASCII(unvendored, "url")
}

func isURLName(name string) bool {
	if len(name) > len("url") {
		name = Unescape(name)
	}

	return len(name) == len("url") && name[0]|asciiCaseBit == 'u' && name[1]|asciiCaseBit == 'r' &&
		name[2]|asciiCaseBit == 'l'
}

func codePointAt(text string, index int) (rune, int) {
	char := text[index]
	if char >= utf8.RuneSelf {
		return utf8.DecodeRuneInString(text[index:])
	}

	switch char {
	case 0:
		return utf8.RuneError, 1
	case '\r', '\f':
		return '\n', whitespaceLength(text, index)
	default:
		return rune(char), 1
	}
}

func whitespaceLength(text string, index int) int {
	if index >= len(text) || !isWhitespaceByte(text[index]) {
		return 0
	}

	if strings.HasPrefix(text[index:], "\r\n") {
		return len("\r\n")
	}

	return 1
}

func isWhitespaceByte(char byte) bool {
	return char == ' ' || char == '\t' || isNewlineByte(char)
}

func isNewlineByte(char byte) bool {
	return char == '\n' || char == '\r' || char == '\f'
}

func isWhitespace(codePoint rune) bool {
	return codePoint == ' ' || codePoint == '\t' || codePoint == '\n'
}

func isDigit[Char byte | rune](char Char) bool {
	return '0' <= char && char <= '9'
}

func isHexDigit(char byte) bool {
	lower := char | asciiCaseBit

	return isDigit(char) || 'a' <= lower && lower <= 'f'
}

func isLetter(char byte) bool {
	lower := char | asciiCaseBit

	return 'a' <= lower && lower <= 'z'
}

func isIdentStart(codePoint rune) bool {
	if codePoint >= utf8.RuneSelf {
		return isNonASCIIIdent(codePoint)
	}

	lower := codePoint | asciiCaseBit

	return 'a' <= lower && lower <= 'z' || codePoint == '_'
}

func isIdent(codePoint rune) bool {
	return isIdentStart(codePoint) || isDigit(codePoint) || codePoint == '-'
}

func isNonASCIIIdent(codePoint rune) bool {
	ranges := [...]struct{ low, high rune }{
		{0xB7, 0xB7},
		{0xC0, 0xD6},
		{0xD8, 0xF6},
		{0xF8, 0x37D},
		{0x37F, 0x1FFF},
		{0x200C, 0x200D},
		{0x203F, 0x2040},
		{0x2070, 0x218F},
		{0x2C00, 0x2FEF},
		{0x3001, 0xD7FF},
		{0xF900, 0xFDCF},
		{0xFDF0, 0xFFFD},
		{0x10000, utf8.MaxRune},
	}

	for _, span := range ranges {
		if codePoint < span.low {
			return false
		}

		if codePoint <= span.high {
			return true
		}
	}

	return false
}

func isBadURLByte(char byte) bool {
	return char == '"' || char == '\'' || char == '(' || isNonPrintable(char)
}

func isNonPrintable(char byte) bool {
	return 0 < char && char <= 0x08 || char == 0x0B || 0x0E <= char && char <= 0x1F ||
		char == 0x7F
}
