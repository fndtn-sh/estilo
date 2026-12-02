package estilo

import (
	"strings"
	"unicode/utf8"
)

const (
	andWord         = "and"
	orWord          = "or"
	notWord         = "not"
	varWord         = "var"
	urlWord         = "url"
	urlPrefixWord   = "url-prefix"
	defaultFlag     = "default"
	elseName        = "@else"
	ifName          = "@if"
	elseIfName      = "@elseif"
	whitespaceBytes = " \t\n\r\f"

	maxExpressionDepth = 4 * maxNesting

	namespaceTokens = 2
	ellipsisTokens  = 3
	flagTokens      = 2
	prefixTokens    = 2
)

type scssParser struct {
	check    *scssChecker
	source   string
	tokens   []Token
	pos      int
	fallback Span
	err      Error
	failed   bool
	atEnd    bool
}

type ifCall struct {
	paren  int
	legacy bool
}

type parserState struct {
	pos    int
	err    Error
	failed bool
	atEnd  bool
}

func (p *scssParser) save() parserState {
	return parserState{pos: p.pos, err: p.err, failed: p.failed, atEnd: p.atEnd}
}

func (p *scssParser) restore(saved parserState) {
	p.pos, p.err, p.failed, p.atEnd = saved.pos, saved.err, saved.failed, saved.atEnd
}

func (p *scssParser) fail(code ErrorCode, index int) bool {
	if p.failed {
		return false
	}

	p.failed = true
	p.err = Error{Span: p.fallback, Code: code}
	p.atEnd = index >= len(p.tokens)

	last := min(index, len(p.tokens)-1)
	for last >= 0 && isTrivia(p.tokens[last].Kind) {
		last--
	}

	if last >= 0 {
		p.err.Span = p.tokens[last].Span
	}

	return false
}

func (p *scssParser) descend() bool {
	if p.check.depth >= maxExpressionDepth {
		p.pos = len(p.tokens)

		return p.fail(ErrNestingTooDeep, p.pos)
	}

	p.check.depth++

	return true
}

func (p *scssParser) ascend() {
	p.check.depth--
}

func (p *scssParser) failFlag(bang int) bool {
	if p.failed {
		return false
	}

	p.fail(ErrInvalidFlag, bang)

	if bang+1 < len(p.tokens) && !isTrivia(p.kind(bang+1)) {
		p.err.End = p.tokens[bang+1].End
	}

	return false
}

func (p *scssParser) adopt(child *scssParser) bool {
	if !child.failed {
		return true
	}

	if !p.failed {
		p.failed, p.err, p.atEnd = true, child.err, child.atEnd
	}

	return false
}

func (p *scssParser) next(index int) int {
	for index < len(p.tokens) && isTrivia(p.tokens[index].Kind) {
		index++
	}

	return index
}

func (p *scssParser) skip() {
	p.pos = p.next(p.pos)
}

func (p *scssParser) exhausted() bool {
	return p.next(p.pos) >= len(p.tokens)
}

func (p *scssParser) kind(index int) TokenKind {
	if index >= len(p.tokens) {
		return endOfTokens
	}

	return p.tokens[index].Kind
}

func (p *scssParser) text(index int) string {
	if index >= len(p.tokens) {
		return ""
	}

	return p.source[p.tokens[index].Start:p.tokens[index].End]
}

func (p *scssParser) isDelim(index int, delim string) bool {
	return p.kind(index) == DelimToken && p.text(index) == delim
}

func (p *scssParser) adjacent(index int) bool {
	return index > 0 && index < len(p.tokens) && !isTrivia(p.tokens[index-1].Kind)
}

func (p *scssParser) adjacentDelim(index int, delim string) bool {
	return p.adjacent(index) && p.isDelim(index, delim)
}

func (p *scssParser) adjacentKind(index int, kind TokenKind) bool {
	return p.adjacent(index) && p.kind(index) == kind
}

func (p *scssParser) keyword(index int, word string) bool {
	return p.kind(index) == IdentToken && strings.EqualFold(Unescape(p.text(index)), word)
}

func (p *scssParser) scanKeyword(word string) bool {
	p.skip()

	if !p.keyword(p.pos, word) {
		return false
	}

	p.pos++

	return true
}

func (p *scssParser) expect(kind TokenKind) bool {
	p.skip()

	if p.kind(p.pos) != kind {
		return p.fail(ErrInvalidExpression, p.pos)
	}

	p.pos++

	return true
}

func (p *scssParser) expectEnd(code ErrorCode) bool {
	p.skip()

	if p.pos < len(p.tokens) {
		return p.fail(code, p.pos)
	}

	return !p.failed
}

func (p *scssParser) isNonASCIIDelim(index int) bool {
	text := p.text(index)

	return p.kind(index) == DelimToken && text != "" && text[0] >= utf8.RuneSelf
}

func isPrivate(name string) bool {
	name = Unescape(name)

	return name == "" || name[0] == '-' || name[0] == '_'
}

func normalized(name string) string {
	return strings.ReplaceAll(Unescape(name), "_", "-")
}
