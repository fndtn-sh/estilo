package estilo

import (
	"cmp"
	"math"
	"slices"
	"sort"
	"strings"
)

const (
	scratchTokens = 64
	scratchNames  = 16
)

type scssChecker struct {
	sheet      *Sheet
	errors     []Error
	lowestEnds []int
	scratch    []Token
	seen       []string
	indexed    map[scopedName]struct{}
	region     scssParser
	dialect    Dialect

	interpolations interpolationReader
	ifCalls        map[ifCall]parserState
	legacyIfs      int
	depth          int

	tokenBuffer [scratchTokens]Token
	nameBuffer  [scratchNames]string
}

type nameSet struct {
	check *scssChecker
	base  int
}

type scopedName struct {
	base int
	name string
}

func (c *scssChecker) nameSet() nameSet {
	return nameSet{check: c, base: len(c.seen)}
}

func (s *nameSet) add(name string) bool {
	check := s.check
	added := check.seen[s.base:]

	if len(added) < scratchNames {
		if slices.Contains(added, name) {
			return false
		}

		check.seen = append(check.seen, name)

		return true
	}

	if check.indexed == nil {
		check.indexed = make(map[scopedName]struct{})
	}

	if len(added) == scratchNames {
		for _, seen := range added {
			check.indexed[scopedName{base: s.base, name: seen}] = struct{}{}
		}
	}

	key := scopedName{base: s.base, name: name}
	if _, found := check.indexed[key]; found {
		return false
	}

	check.indexed[key] = struct{}{}
	check.seen = append(check.seen, name)

	return true
}

func (s *nameSet) empty() bool {
	return len(s.check.seen) == s.base
}

func (s *nameSet) release() {
	added := s.check.seen[s.base:]
	if len(added) >= scratchNames {
		for _, name := range added {
			delete(s.check.indexed, scopedName{base: s.base, name: name})
		}
	}

	s.check.seen = s.check.seen[:s.base]
}

func (c *scssChecker) report(span Span, code ErrorCode) {
	c.errors = append(c.errors, Error{Span: span, Code: code})
}

func (c *scssChecker) finish(p *scssParser) {
	if !p.failed {
		return
	}

	within := p.err.Span
	if p.atEnd {
		within = p.fallback
	}

	if c.reportedWithin(within) {
		return
	}

	c.errors = append(c.errors, p.err)
}

func (c *scssChecker) reportedWithin(within Span) bool {
	errors := c.sheet.Errors
	if c.lowestEnds == nil {
		c.lowestEnds = make([]int, len(errors)+1)
		c.lowestEnds[len(errors)] = math.MaxInt

		for index := len(errors) - 1; index >= 0; index-- {
			c.lowestEnds[index] = min(errors[index].End, c.lowestEnds[index+1])
		}
	}

	first, _ := slices.BinarySearchFunc(
		errors,
		within.Start,
		func(found Error, start int) int {
			return cmp.Compare(found.Start, start)
		},
	)

	return c.lowestEnds[first] <= within.End
}

func (c *scssChecker) index(offset int) int {
	tokens := c.sheet.Tokens

	return sort.Search(len(tokens), func(index int) bool { return tokens[index].Start >= offset })
}

func (c *scssChecker) parser(tokens tokenRange, fallback Span) *scssParser {
	c.scratch = appendSplitFunctions(
		c.scratch[:0],
		c.sheet.Tokens[tokens.from:max(tokens.from, tokens.to)],
	)
	clear(c.ifCalls)
	c.region = scssParser{
		check:    c,
		source:   c.sheet.Source,
		tokens:   c.scratch,
		fallback: fallback,
	}

	return &c.region
}

func appendSplitFunctions(dst, tokens []Token) []Token {
	for _, token := range tokens {
		if token.Kind != FunctionToken {
			dst = append(dst, token)

			continue
		}

		paren := token.End - len("(")
		dst = append(dst,
			Token{Span: Span{Start: token.Start, End: paren}, Kind: IdentToken},
			Token{Span: Span{Start: paren, End: token.End}, Kind: OpenParenToken},
		)
	}

	return dst
}

func (c *scssChecker) name(node *Node) string {
	return c.sheet.Source[node.Name.Start:node.Name.End]
}

func (c *scssChecker) ruleName(node *Node) string {
	name := c.name(node)
	if strings.Contains(name, "#{") || strings.IndexByte(name, '\\') < 0 {
		return name
	}

	return "@" + Unescape(name[len("@"):])
}

type tokenRange struct {
	from int
	to   int
}

func (c *scssChecker) prelude(node *Node) tokenRange {
	from := c.index(node.Name.End)
	if node.Block != nil {
		return tokenRange{from: from, to: c.index(node.Block.Start - len("{"))}
	}

	return tokenRange{from: from, to: c.statementEnd(node)}
}

func (c *scssChecker) statementEnd(node *Node) int {
	end := c.index(node.End)
	if end > 0 && c.sheet.Tokens[end-1].Kind == SemicolonToken &&
		c.sheet.Tokens[end-1].End == node.End {
		end--
	}

	return end
}

func (c *scssChecker) value(node *Node) tokenRange {
	from := c.index(node.Name.End)
	for from < len(c.sheet.Tokens) && c.sheet.Tokens[from].Kind != ColonToken {
		from++
	}

	from++

	if node.Block != nil {
		return tokenRange{from: from, to: c.index(node.Block.Start - len("{"))}
	}

	return tokenRange{from: from, to: max(from, c.statementEnd(node))}
}

func (p *scssParser) embedded(index int) bool {
	token := p.tokens[index]
	text := p.source[token.Start:token.End]

	for offset := 0; offset < len(text); offset++ {
		if text[offset] == '\\' {
			offset++

			continue
		}

		if !strings.HasPrefix(text[offset:], "#{") {
			continue
		}

		end, ok := p.embeddedInterpolation(index, token.Start+offset)
		if !ok {
			return false
		}

		offset = end - token.Start - 1
	}

	return true
}

func (p *scssParser) embeddedInterpolation(index, start int) (int, bool) {
	end := p.contentEnd(index)

	tokens, closed := p.check.interpolations.tokens(start, end)
	if !closed {
		return end, p.kind(index) != CommentToken || p.fail(ErrInvalidExpression, index)
	}

	closer := tokens[len(tokens)-1]
	child := &scssParser{
		check:    p.check,
		source:   p.source,
		tokens:   splitFunctions(tokens),
		fallback: Span{Start: start, End: closer.End},
	}

	child.interpolation()

	return closer.End, p.adopt(child)
}

func (p *scssParser) contentEnd(index int) int {
	token := p.tokens[index]
	text := p.source[token.Start:token.End]

	switch {
	case token.Kind == CommentToken && strings.HasSuffix(text, "*/"):
		return token.End - len("*/")
	case token.Kind == StringToken && len(text) > 1 && text[len(text)-1] == text[0],
		token.Kind == URLToken:
		return token.End - len(")")
	default:
		return token.End
	}
}

func splitFunctions(tokens []Token) []Token {
	if !slices.ContainsFunc(tokens, func(token Token) bool {
		return token.Kind == FunctionToken
	}) {
		return tokens
	}

	return appendSplitFunctions(nil, tokens)
}
