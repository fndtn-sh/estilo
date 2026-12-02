package estilo

import "strings"

type customPhase uint8

const (
	outsideCustomName customPhase = iota
	inCustomName
	afterCustomName
)

type customValues struct {
	atRules        func(name string) atRule
	openers        []TokenKind
	rawBlocks      []rawBlock
	prelude        []string
	blocks         int
	interpolations int
	inside         int
	brackets       int
	phase          customPhase
	statement      bool
	value          bool
	plainStrings   bool
	argumentStart  bool
}

func (t *tokenizer) tokenizeStatements(atRules func(name string) atRule) {
	values := customValues{atRules: atRules, statement: true}

	for t.pos < len(t.source) {
		token := t.appendToken()

		if values.value {
			values.inValue(token.Kind)
		} else {
			values.outside(token.Kind, t.source[token.Start:token.End])
		}

		t.raw = values.value && values.inside == 0
		t.stringInterpolation = t.interpolation && (!values.plainStrings || !values.argumentStart)
	}
}

func (v *customValues) outside(kind TokenKind, text string) {
	switch {
	case isTrivia(kind):
		if v.phase == inCustomName && v.interpolations == 0 {
			v.phase = afterCustomName
		}
	case v.interpolations > 0:
		v.inInterpolation(kind)
	case !v.continuesName(kind, text):
		v.next(kind, text)
	default:
	}
}

func (v *customValues) next(kind TokenKind, text string) {
	v.phase = outsideCustomName
	v.inPlainPrelude(kind)

	switch kind {
	case OpenCurlyToken:
		v.openBlock()
	case CloseCurlyToken:
		v.closeBlock()
	case SemicolonToken:
		v.prelude = nil
	case InterpolationToken:
		v.interpolations++
	case AtKeywordToken:
		v.startAtRule(text)
	case IdentToken:
		v.startName(text)
	default:
	}

	v.statement = kind == OpenCurlyToken || kind == CloseCurlyToken ||
		kind == SemicolonToken
}

func (v *customValues) startAtRule(text string) {
	if !v.statement || v.atRules == nil {
		return
	}

	rule := v.atRules(text[len("@"):])
	v.prelude = rule.rawDeclarations
	v.plainStrings, v.argumentStart = rule.plainStrings, rule.plainStrings
	v.brackets = 0
}

func (v *customValues) inPlainPrelude(kind TokenKind) {
	v.argumentStart = false

	if !v.plainStrings {
		return
	}

	switch kind {
	case OpenCurlyToken, CloseCurlyToken, SemicolonToken:
		v.plainStrings = false
	case OpenParenToken, OpenSquareToken, FunctionToken:
		v.brackets++
	case CloseParenToken, CloseSquareToken:
		v.brackets = max(v.brackets-1, 0)
	case CommaToken:
		v.argumentStart = v.brackets == 0
	default:
	}
}

func (v *customValues) startName(text string) {
	if !v.statement {
		return
	}

	switch {
	case strings.HasPrefix(text, "--"):
		v.phase = inCustomName
	case namesInclude(v.rawNames(), text):
		v.phase = afterCustomName
	default:
	}
}

type rawBlock struct {
	names []string
	depth int
}

func (v *customValues) openBlock() {
	v.blocks++

	if v.prelude != nil {
		v.rawBlocks = append(
			v.rawBlocks,
			rawBlock{names: v.prelude, depth: v.blocks},
		)
	}

	v.prelude = nil
}

func (v *customValues) closeBlock() {
	v.prelude = nil

	if v.blocks == 0 {
		return
	}

	if innermost := len(v.rawBlocks) - 1; innermost >= 0 &&
		v.rawBlocks[innermost].depth == v.blocks {
		v.rawBlocks = v.rawBlocks[:innermost]
	}

	v.blocks--
}

func (v *customValues) rawNames() []string {
	if len(v.rawBlocks) == 0 {
		return nil
	}

	return v.rawBlocks[len(v.rawBlocks)-1].names
}

func (v *customValues) inInterpolation(kind TokenKind) {
	switch kind {
	case InterpolationToken, OpenCurlyToken:
		v.interpolations++
	case CloseCurlyToken:
		v.interpolations--
	default:
	}
}

func (v *customValues) continuesName(kind TokenKind, text string) bool {
	if v.phase == outsideCustomName {
		return false
	}

	if kind == ColonToken {
		v.phase = outsideCustomName
		v.value = true
		v.statement = false
		v.openers = v.openers[:0]

		return true
	}

	if v.phase != inCustomName {
		return false
	}

	switch kind {
	case IdentToken, NumberToken, DimensionToken:
		return true
	case InterpolationToken:
		v.interpolations++

		return true
	case DelimToken:
		return text == "-"
	default:
		return false
	}
}

func (v *customValues) inValue(kind TokenKind) {
	switch {
	case isOpener(kind):
		v.openers = append(v.openers, kind)
		if kind == InterpolationToken {
			v.inside++
		}
	case isCloser(kind):
		v.close(kind)
	case kind == SemicolonToken && len(v.openers) == 0:
		v.value = false
		v.statement = true
	default:
	}
}

func (v *customValues) close(kind TokenKind) {
	innermost := len(v.openers) - 1
	if innermost < 0 {
		v.value = false
		v.statement = kind == CloseCurlyToken

		if kind == CloseCurlyToken {
			v.closeBlock()
		}

		return
	}

	opener := v.openers[innermost]
	if closerOf(opener) != kind {
		return
	}

	v.openers = v.openers[:innermost]
	if opener == InterpolationToken {
		v.inside--
	}
}
