package estilo_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/fndtn-sh/estilo"
)

type corpusCase struct {
	Name   string        `json:"name"`
	Input  string        `json:"input"`
	Tokens []corpusToken `json:"tokens"`
}

type corpusToken struct {
	Type       string          `json:"type"`
	Raw        string          `json:"raw"`
	Structured json.RawMessage `json:"structured"`
	Start      int             `json:"start"`
	End        int             `json:"end"`
}

func TestTokenizeConformance(t *testing.T) {
	t.Parallel()

	lines := readTestdata(t, "css-tokenizer-tests/cases.jsonl")

	kinds := map[string]estilo.TokenKind{"comment": estilo.CommentToken}
	for kind := estilo.WhitespaceToken; kind <= estilo.CloseCurlyToken; kind++ {
		if kind != estilo.CommentToken {
			kinds[kind.String()+"-token"] = kind
		}
	}

	count := 0

	for line := range strings.Lines(lines) {
		var test corpusCase

		err := json.Unmarshal([]byte(line), &test)
		if err != nil {
			t.Fatal(err)
		}

		count++

		t.Run(test.Name, func(t *testing.T) {
			t.Parallel()
			checkCorpusCase(t, kinds, test)
		})
	}

	if count != 287 {
		t.Fatalf("read %d corpus cases, want 287", count)
	}
}

func checkCorpusCase(t *testing.T, kinds map[string]estilo.TokenKind, test corpusCase) {
	t.Helper()

	tokens := estilo.Parse(test.Input, nil).Tokens

	want := make([]estilo.Token, len(test.Tokens))
	for index, token := range test.Tokens {
		kind, known := kinds[token.Type]
		if !known {
			t.Fatalf("unknown corpus token type %q", token.Type)
		}

		want[index] = estilo.Token{
			Span: estilo.Span{Start: token.Start, End: token.End},
			Kind: kind,
		}
	}

	if !slices.Equal(tokens, want) {
		t.Fatalf("Parse(%q).Tokens\n got %v\nwant %v", test.Input, tokens, want)
	}

	for _, token := range test.Tokens {
		checkValue(t, kinds[token.Type], token)
	}
}

func checkValue(t *testing.T, kind estilo.TokenKind, token corpusToken) {
	t.Helper()

	var name string

	switch kind {
	case estilo.IdentToken:
		name = token.Raw
	case estilo.FunctionToken:
		name = strings.TrimSuffix(token.Raw, "(")
	case estilo.AtKeywordToken, estilo.HashToken:
		name = token.Raw[1:]
	default:
		return
	}

	var structured struct {
		Value string `json:"value"`
	}

	err := json.Unmarshal(token.Structured, &structured)
	if err != nil {
		t.Fatal(err)
	}

	if got := estilo.Unescape(name); got != structured.Value {
		t.Errorf("estilo.Unescape(%q) = %q, want %q", name, got, structured.Value)
	}
}
