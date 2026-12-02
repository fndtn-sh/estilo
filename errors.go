package estilo

// Error is a syntax error at a span of the source.
type Error struct {
	Span

	Code ErrorCode
}

// ErrorCode names a syntax error in kebab-case.
type ErrorCode string

const (
	// ErrBadString is a string that a newline ends before its closing quote.
	ErrBadString ErrorCode = "bad-string"
	// ErrBadURL is an unquoted url(…) holding a character or escape that url forbids.
	ErrBadURL ErrorCode = "bad-url"
	// ErrInvalidEscape is a \ before a newline outside a string and an unquoted url(…).
	ErrInvalidEscape ErrorCode = "invalid-escape"
	// ErrUnclosedComment is a /* comment that the source ends inside.
	ErrUnclosedComment ErrorCode = "unclosed-comment"
	// ErrUnclosedEscape is a \ at the end of the source outside a string.
	ErrUnclosedEscape ErrorCode = "unclosed-escape"
	// ErrUnclosedString is a string that the source ends inside.
	ErrUnclosedString ErrorCode = "unclosed-string"
	// ErrUnclosedURL is an unquoted url(…) that the source ends inside.
	ErrUnclosedURL ErrorCode = "unclosed-url"

	// ErrInvalidDeclaration is text starting like a declaration that reads as neither one nor a rule.
	ErrInvalidDeclaration ErrorCode = "invalid-declaration"
	// ErrInvalidRule is a qualified rule the tree builder drops, or an at-rule its dialect rejects.
	ErrInvalidRule ErrorCode = "invalid-rule"
	// ErrNestingTooDeep is a {, (, [ or function nested more than 512 levels deep.
	ErrNestingTooDeep ErrorCode = "nesting-too-deep"
	// ErrUnclosedBlock is a {, (, [ or function that the source ends inside.
	ErrUnclosedBlock ErrorCode = "unclosed-block"
	// ErrUnmatchedBracket is a }, ) or ] that closes nothing.
	ErrUnmatchedBracket ErrorCode = "unmatched-bracket"

	// ErrMisplacedAtRule is an at-rule that stands where its dialect does not let it.
	ErrMisplacedAtRule ErrorCode = "misplaced-at-rule"
	// ErrMisplacedDeclaration is a declaration in a block that admits none.
	ErrMisplacedDeclaration ErrorCode = "misplaced-declaration"
	// ErrMisplacedRule is a qualified rule in a block that admits none.
	ErrMisplacedRule ErrorCode = "misplaced-rule"
	// ErrMissingBlock is an at-rule without the block, or the contents, its dialect requires.
	ErrMissingBlock ErrorCode = "missing-block"
	// ErrUnexpectedBlock is an at-rule with a block, or contents, its dialect forbids.
	ErrUnexpectedBlock ErrorCode = "unexpected-block"

	// ErrUnclosedInterpolation is a #{ that the source ends inside.
	ErrUnclosedInterpolation ErrorCode = "unclosed-interpolation"
	// ErrInvalidExpression is a value its dialect reads as an expression that does not parse.
	ErrInvalidExpression ErrorCode = "invalid-expression"
	// ErrInvalidPrelude is an at-rule prelude that does not follow its dialect's grammar.
	ErrInvalidPrelude ErrorCode = "invalid-prelude"
	// ErrInvalidFlag is a flag after a value that its declaration does not take.
	ErrInvalidFlag ErrorCode = "invalid-flag"
)

// ErrorCodes returns every ErrorCode the parser reports, in a new slice.
func ErrorCodes() []ErrorCode {
	return []ErrorCode{
		ErrBadString,
		ErrBadURL,
		ErrInvalidEscape,
		ErrUnclosedComment,
		ErrUnclosedEscape,
		ErrUnclosedString,
		ErrUnclosedURL,
		ErrInvalidDeclaration,
		ErrInvalidRule,
		ErrNestingTooDeep,
		ErrUnclosedBlock,
		ErrUnmatchedBracket,
		ErrMisplacedAtRule,
		ErrMisplacedDeclaration,
		ErrMisplacedRule,
		ErrMissingBlock,
		ErrUnexpectedBlock,
		ErrUnclosedInterpolation,
		ErrInvalidExpression,
		ErrInvalidPrelude,
		ErrInvalidFlag,
	}
}
