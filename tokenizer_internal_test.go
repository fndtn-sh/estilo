package estilo

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestTokenizeErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input string
		want  []Error
	}{
		{input: "\"ab\n", want: errorAt(ErrBadString, 0, 3)},
		{input: "'ab\r\n", want: errorAt(ErrBadString, 0, 3)},
		{input: "'ab\rc", want: errorAt(ErrBadString, 0, 3)},
		{input: "'ab\fc", want: errorAt(ErrBadString, 0, 3)},
		{input: "url(a\"b) c", want: errorAt(ErrBadURL, 0, 8)},
		{input: "url(a b) c", want: errorAt(ErrBadURL, 0, 8)},
		{input: "url(a\\\nb) c", want: errorAt(ErrBadURL, 0, 9)},
		{input: "url(a\x01\\)) c", want: errorAt(ErrBadURL, 0, 9)},
		{input: "a \\\n", want: errorAt(ErrInvalidEscape, 2, 3)},
		{input: "a \\\r", want: errorAt(ErrInvalidEscape, 2, 3)},
		{input: "a \\\f", want: errorAt(ErrInvalidEscape, 2, 3)},
		{input: "a /* b", want: errorAt(ErrUnclosedComment, 2, 6)},
		{input: "a /* b */ /*", want: errorAt(ErrUnclosedComment, 10, 12)},
		{input: "a\\", want: errorAt(ErrUnclosedEscape, 1, 2)},
		{input: "#\\", want: errorAt(ErrUnclosedEscape, 1, 2)},
		{input: "'ab", want: errorAt(ErrUnclosedString, 0, 3)},
		{input: "'ab\\", want: errorAt(ErrUnclosedString, 0, 4)},
		{input: "url(a", want: errorAt(ErrUnclosedURL, 0, 5)},
		{input: "url( a ", want: errorAt(ErrUnclosedURL, 0, 7)},
		{
			input: "url(a\\",
			want: []Error{
				{Span: Span{Start: 0, End: 6}, Code: ErrUnclosedURL},
				{Span: Span{Start: 5, End: 6}, Code: ErrUnclosedEscape},
			},
		},
		{
			input: "url(a'\\",
			want: []Error{
				{Span: Span{Start: 0, End: 7}, Code: ErrBadURL},
				{Span: Span{Start: 6, End: 7}, Code: ErrUnclosedEscape},
			},
		},
		{input: "a { b: url(c) \"d\\\ne\" }"},
	}

	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()

			_, got := tokenize(test.input, Span{End: len(test.input)}, &Dialect{})
			if !slices.Equal(got, test.want) {
				t.Errorf("Tokenize(%q) errors\n got %v\nwant %v", test.input, got, test.want)
			}
		})
	}
}

func errorAt(code ErrorCode, start, end int) []Error {
	return []Error{{Span: Span{Start: start, End: end}, Code: code}}
}

func TestTokenizeOffsets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		source string
		within Span
		want   []Token
		errors []Error
	}{
		{
			name:   "window in the middle of a larger text",
			source: "<style>a{b:c}</style>",
			within: Span{Start: 7, End: 13},
			want: []Token{
				token(IdentToken, 7, 8),
				token(OpenCurlyToken, 8, 9),
				token(IdentToken, 9, 10),
				token(ColonToken, 10, 11),
				token(IdentToken, 11, 12),
				token(CloseCurlyToken, 12, 13),
			},
		},
		{
			name:   "window ends inside a string",
			source: "x'ab'",
			within: Span{Start: 1, End: 4},
			want:   []Token{token(StringToken, 1, 4)},
			errors: errorAt(ErrUnclosedString, 1, 4),
		},
		{
			name:   "window ends between CR and LF",
			source: "a\r\nb",
			within: Span{Start: 0, End: 2},
			want:   []Token{token(IdentToken, 0, 1), token(WhitespaceToken, 1, 2)},
		},
		{
			name:   "window ends inside a multi-byte sequence",
			source: "a\u00e9",
			within: Span{Start: 0, End: 2},
			want:   []Token{token(IdentToken, 0, 2)},
		},
		{
			name:   "BOM at window start",
			source: "x\uFEFFa",
			within: Span{Start: 1, End: 5},
			want:   []Token{token(IdentToken, 4, 5)},
		},
		{
			name:   "BOM elsewhere is an ident code point",
			source: "a\uFEFF \uFEFF",
			within: Span{Start: 0, End: 8},
			want: []Token{
				token(IdentToken, 0, 4),
				token(WhitespaceToken, 4, 5),
				token(IdentToken, 5, 8),
			},
		},
		{
			name:   "CRLF in a string escape",
			source: "\"a\\\r\nb\"",
			within: Span{Start: 0, End: 7},
			want:   []Token{token(StringToken, 0, 7)},
		},
		{
			name:   "CRLF after a hex escape",
			source: "\\41\r\nb",
			within: Span{Start: 0, End: 6},
			want:   []Token{token(IdentToken, 0, 6)},
		},
		{
			name:   "CRLF in a bad string",
			source: "\"a\r\nb",
			within: Span{Start: 0, End: 5},
			want: []Token{
				token(BadStringToken, 0, 2),
				token(WhitespaceToken, 2, 4),
				token(IdentToken, 4, 5),
			},
			errors: errorAt(ErrBadString, 0, 2),
		},
		{
			name:   "NUL in an ident",
			source: "a\x00b c",
			within: Span{Start: 0, End: 5},
			want: []Token{
				token(IdentToken, 0, 3),
				token(WhitespaceToken, 3, 4),
				token(IdentToken, 4, 5),
			},
		},
		{
			name:   "invalid UTF-8",
			source: "a\xffb \xc3 \xed\xa0\x80",
			within: Span{Start: 0, End: 9},
			want: []Token{
				token(IdentToken, 0, 3),
				token(WhitespaceToken, 3, 4),
				token(IdentToken, 4, 5),
				token(WhitespaceToken, 5, 6),
				token(IdentToken, 6, 9),
			},
		},
		{
			name:   "non-ASCII code points outside the ident ranges are delims",
			source: "§×a",
			within: Span{Start: 0, End: 5},
			want: []Token{
				token(DelimToken, 0, 2),
				token(DelimToken, 2, 4),
				token(IdentToken, 4, 5),
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			tokens, errs := tokenize(test.source, test.within, &Dialect{})
			if !slices.Equal(tokens, test.want) {
				t.Errorf("Tokenize(%q, %v)\n got %v\nwant %v", test.source, test.within, tokens,
					test.want)
			}

			if !slices.Equal(errs, test.errors) {
				t.Errorf("Tokenize(%q, %v) errors\n got %v\nwant %v", test.source, test.within,
					errs, test.errors)
			}
		})
	}
}

func TestTokenizeDialectOptions(t *testing.T) {
	t.Parallel()

	sass := &Dialect{
		LineComments:  true,
		Interpolation: true,
		Variables:     true,
		URLFunctions:  true,
	}
	plain := *sass
	plain.atRules = func(name string) atRule {
		return atRule{plainStrings: name == "a"}
	}

	tests := []struct {
		dialect *Dialect
		source  string
		want    string
		errors  []Error
	}{
		{
			dialect: &Dialect{},
			source:  "a // b c",
			want: `ident"a" | whitespace | delim"/" | delim"/" | whitespace | ` +
				`ident"b" | whitespace | ident"c"`,
		},
		{dialect: sass, source: "a // b\nc", want: `ident"a" | whitespace | line-comment"// b" | ` +
			`whitespace | ident"c"`},
		{dialect: sass, source: `"a//b" url(c//d)`, want: `string"\"a//b\"" | whitespace | ` +
			`url"url(c//d)"`},
		{
			dialect: sass,
			source:  "{--x: a // b; c: d // e\n}",
			want: `{ | ident"--x" | colon | whitespace | ident"a" | whitespace | delim"/" | delim"/" | ` +
				`whitespace | ident"b" | semicolon | whitespace | ident"c" | colon | whitespace | ` +
				`ident"d" | whitespace | line-comment"// e" | whitespace | }`,
		},
		{
			dialect: sass,
			source:  "--#{$a} : (b // c) #{d // e\n} // f",
			want: `ident"--" | interpolation | variable"$a" | } | whitespace | colon | whitespace | ( | ` +
				`ident"b" | whitespace | delim"/" | delim"/" | whitespace | ident"c" | ) | whitespace | ` +
				`interpolation | ident"d" | whitespace | line-comment"// e" | whitespace | } | ` +
				`whitespace | delim"/" | delim"/" | whitespace | ident"f"`,
		},
		{
			dialect: sass,
			source:  "a: #{--x: b // c\n}",
			want: `ident"a" | colon | whitespace | interpolation | ident"--x" | colon | whitespace | ` +
				`ident"b" | whitespace | line-comment"// c" | whitespace | }`,
		},
		{dialect: sass, source: `#{a}-b "c#{"}"}d"`, want: `interpolation | ident"a" | } | ` +
			`ident"-b" | whitespace | string"\"c#{\"}\"}d\""`},
		{dialect: sass, source: "url(#{a}/b) url($c) url(d e)", want: `url"url(#{a}/b)" | ` +
			`whitespace | function"url(" | variable"$c" | ) | whitespace | function"url(" | ` +
			`ident"d" | whitespace | ident"e" | )`},
		{dialect: sass, source: "$a-b ns.$c $1 $", want: `variable"$a-b" | whitespace | ` +
			`ident"ns" | delim"." | variable"$c" | whitespace | delim"$" | number"1" | whitespace | ` +
			`delim"$"`},
		{
			dialect: sass,
			source:  `"a#{b`,
			want:    `string"\"a#{b"`,
			errors: []Error{
				{Span: Span{Start: 2, End: 4}, Code: ErrUnclosedInterpolation},
			},
		},
		{
			dialect: &plain,
			source:  `@a "b#{", (c, "d#{e}") "f#{g}";`,
			want: `at-keyword | whitespace | string"\"b#{\"" | comma | whitespace | ( | ident"c" | ` +
				`comma | whitespace | string"\"d#{e}\"" | ) | whitespace | string"\"f#{g}\"" | semicolon`,
		},
	}

	for _, test := range tests {
		t.Run(test.source, func(t *testing.T) {
			t.Parallel()

			tokens, errs := tokenize(test.source, Span{End: len(test.source)}, test.dialect)
			if got := describe(test.source, tokens); got != test.want {
				t.Errorf("Tokenize(%q)\n got %s\nwant %s", test.source, got, test.want)
			}

			if !slices.Equal(errs, test.errors) {
				t.Errorf("Tokenize(%q) errors\n got %v\nwant %v", test.source, errs, test.errors)
			}
		})
	}
}

func describe(source string, tokens []Token) string {
	described := make([]string, len(tokens))

	for index, token := range tokens {
		described[index] = token.Kind.String()

		switch token.Kind {
		case IdentToken, FunctionToken, StringToken, URLToken,
			DelimToken, NumberToken, LineCommentToken, VariableToken:
			described[index] += strconv.Quote(source[token.Start:token.End])
		default:
		}
	}

	return strings.Join(described, " | ")
}

func token(kind TokenKind, start, end int) Token {
	return Token{Span: Span{Start: start, End: end}, Kind: kind}
}
