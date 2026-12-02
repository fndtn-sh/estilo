package estilo_test

import (
	"bufio"
	"encoding/json"
	"strings"
	"testing"

	"github.com/fndtn-sh/estilo"
)

func FuzzParse(f *testing.F) {
	for _, path := range goldenPaths(f) {
		f.Add(readGolden(f, path).input(f))
	}

	for _, source := range tokenizerInputs(f) {
		f.Add(source)
	}

	for _, source := range parsingInputs(f) {
		f.Add(source)
	}

	f.Fuzz(func(t *testing.T, source string) {
		window := fuzzWindow(source)

		for name, dialect := range dialects() {
			checkSheet(t, estilo.Parse(source, dialect()))

			if t.Failed() {
				t.Fatalf("the whole source fails in dialect %s", name)
			}

			checkSheet(t, estilo.ParseWithin(source, window, dialect()))

			if t.Failed() {
				t.Fatalf("the window %v fails in dialect %s", window, name)
			}
		}
	})
}

func fuzzWindow(source string) estilo.Span {
	if source == "" {
		return estilo.Span{Start: 1, End: -1}
	}

	return estilo.Span{
		Start: int(source[0]) % (len(source) + 1),
		End:   len(source) + 1 - int(source[len(source)-1])%(len(source)+2),
	}
}

func tokenizerInputs(tb testing.TB) []string {
	tb.Helper()

	inputs := []string{}
	lines := bufio.NewScanner(strings.NewReader(readTestdata(tb,
		"css-tokenizer-tests/cases.jsonl")))
	lines.Buffer(nil, 1<<20)

	for lines.Scan() {
		var found struct {
			Input string `json:"input"`
		}

		err := json.Unmarshal(lines.Bytes(), &found)
		if err != nil {
			tb.Fatal(err)
		}

		inputs = append(inputs, found.Input)
	}

	err := lines.Err()
	if err != nil {
		tb.Fatal(err)
	}

	return inputs
}

func parsingInputs(tb testing.TB) []string {
	tb.Helper()

	inputs := []string{}

	for _, path := range testdataPaths(tb, "css-parsing-tests/*.json") {
		var pairs []json.RawMessage

		err := json.Unmarshal([]byte(readTestdata(tb, path)), &pairs)
		if err != nil {
			tb.Fatal(path, err)
		}

		for index := 0; index < len(pairs); index += 2 {
			var input string

			err = json.Unmarshal(pairs[index], &input)
			if err != nil {
				tb.Fatal(path, err)
			}

			inputs = append(inputs, input)
		}
	}

	return inputs
}
