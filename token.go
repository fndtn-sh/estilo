package estilo

// Span is the half-open range [Start, End) of byte offsets into the parsed source.
type Span struct {
	Start int
	End   int
}

// TokenKind is the kind of a token.
type TokenKind uint8

const (
	// WhitespaceToken is a run of spaces, tabs and newlines.
	WhitespaceToken TokenKind = iota
	// CommentToken is a /* */ comment, unclosed ones included.
	CommentToken
	// IdentToken is an identifier such as color or --main-color.
	IdentToken
	// FunctionToken is an identifier and the ( that follows it, such as rgb(.
	FunctionToken
	// AtKeywordToken is @ and an identifier, such as @media.
	AtKeywordToken
	// HashToken is # and a name, such as #fff or #main.
	HashToken
	// StringToken is a quoted string with its quotes, or up to the end of the source when unclosed.
	StringToken
	// BadStringToken is a string that a newline ends before its closing quote.
	BadStringToken
	// URLToken is an unquoted url(…), from url( through the ).
	URLToken
	// BadURLToken is an unquoted url(…) holding a character that url forbids.
	BadURLToken
	// DelimToken is a single code point that starts no other token, such as > or !.
	DelimToken
	// NumberToken is a number such as 1, -0.5 or 1e3.
	NumberToken
	// PercentageToken is a number followed by %.
	PercentageToken
	// DimensionToken is a number followed by a unit, such as 10px.
	DimensionToken
	// CDOToken is <!--.
	CDOToken
	// CDCToken is -->.
	CDCToken
	// ColonToken is :.
	ColonToken
	// SemicolonToken is ;.
	SemicolonToken
	// CommaToken is ,.
	CommaToken
	// OpenSquareToken is [.
	OpenSquareToken
	// CloseSquareToken is ].
	CloseSquareToken
	// OpenParenToken is (.
	OpenParenToken
	// CloseParenToken is ).
	CloseParenToken
	// OpenCurlyToken is {.
	OpenCurlyToken
	// CloseCurlyToken is }.
	CloseCurlyToken
	// LineCommentToken is a // comment through the end of its line, with Dialect.LineComments.
	LineCommentToken
	// InterpolationToken is the #{ that opens an interpolation, with Dialect.Interpolation.
	InterpolationToken
	// VariableToken is $ and an identifier, such as $main-color, with Dialect.Variables.
	VariableToken
)

// String returns the name CSS Syntax Level 3 gives the token type, such as ident or [.
func (k TokenKind) String() string {
	names := [...]string{
		WhitespaceToken:    "whitespace",
		CommentToken:       "comment",
		IdentToken:         "ident",
		FunctionToken:      "function",
		AtKeywordToken:     "at-keyword",
		HashToken:          "hash",
		StringToken:        "string",
		BadStringToken:     "bad-string",
		URLToken:           "url",
		BadURLToken:        "bad-url",
		DelimToken:         "delim",
		NumberToken:        "number",
		PercentageToken:    "percentage",
		DimensionToken:     "dimension",
		CDOToken:           "CDO",
		CDCToken:           "CDC",
		ColonToken:         "colon",
		SemicolonToken:     "semicolon",
		CommaToken:         "comma",
		OpenSquareToken:    "[",
		CloseSquareToken:   "]",
		OpenParenToken:     "(",
		CloseParenToken:    ")",
		OpenCurlyToken:     "{",
		CloseCurlyToken:    "}",
		LineCommentToken:   "line-comment",
		InterpolationToken: "interpolation",
		VariableToken:      "variable",
	}

	if int(k) >= len(names) {
		return "unknown"
	}

	return names[k]
}

// Token is a token of the source. Its Span slices the raw text, escapes undecoded.
type Token struct {
	Span

	Kind TokenKind
}

const endOfTokens = TokenKind(255)

func isTrivia(kind TokenKind) bool {
	return kind == WhitespaceToken || kind == CommentToken || kind == LineCommentToken
}

func isOpener(kind TokenKind) bool {
	switch kind {
	case OpenCurlyToken, OpenParenToken, OpenSquareToken, FunctionToken, InterpolationToken:
		return true
	default:
		return false
	}
}

func isCloser(kind TokenKind) bool {
	return kind == CloseCurlyToken || kind == CloseParenToken || kind == CloseSquareToken
}

func closerOf(opener TokenKind) TokenKind {
	switch opener {
	case OpenCurlyToken, InterpolationToken:
		return CloseCurlyToken
	case OpenSquareToken:
		return CloseSquareToken
	default:
		return CloseParenToken
	}
}
