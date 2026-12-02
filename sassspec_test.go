package estilo_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/fndtn-sh/estilo"
)

type sassSpec struct {
	Spec    string `json:"spec"`
	Input   string `json:"input"`
	Message string `json:"message"`
}

func readSassSpecs(tb testing.TB, path string) []sassSpec {
	tb.Helper()

	specs := []sassSpec{}

	for line := range strings.Lines(readTestdata(tb, path)) {
		var spec sassSpec

		err := json.Unmarshal([]byte(line), &spec)
		if err != nil {
			tb.Fatal(path, err)
		}

		specs = append(specs, spec)
	}

	return specs
}

func TestSassSpecAccept(t *testing.T) {
	t.Parallel()

	for _, spec := range readSassSpecs(t, "sass-spec/accept.jsonl") {
		t.Run(spec.Spec, func(t *testing.T) {
			t.Parallel()

			sheet := estilo.Parse(spec.Input, estilo.SCSS())
			checkSheet(t, sheet)

			if len(sheet.Errors) > 0 {
				t.Errorf("%d errors, the first %s %q", len(sheet.Errors), sheet.Errors[0].Code,
					quoted(spec.Input, sheet.Errors[0].Span))
			}
		})
	}
}

func TestSassSpecReject(t *testing.T) {
	t.Parallel()

	for _, spec := range readSassSpecs(t, "sass-spec/reject.jsonl") {
		t.Run(spec.Spec, func(t *testing.T) {
			t.Parallel()

			sheet := estilo.Parse(spec.Input, estilo.SCSS())
			checkSheet(t, sheet)

			if len(sheet.Errors) == 0 {
				t.Errorf("no error; Dart Sass reports %q", spec.Message)
			}
		})
	}
}
