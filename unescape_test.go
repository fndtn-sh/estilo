package estilo_test

import (
	"testing"

	"github.com/fndtn-sh/estilo"
)

func TestUnescape(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want string
	}{
		{text: "color", want: "color"},
		{text: "\\41 b", want: "Ab"},
		{text: "\\31 23", want: "123"},
		{text: "\\000041x", want: "Ax"},
		{text: "\\41\r\nb", want: "Ab"},
		{text: "a\\.b", want: "a.b"},
		{text: "\\0", want: "\uFFFD"},
		{text: "\\D800", want: "\uFFFD"},
		{text: "\\110000", want: "\uFFFD"},
		{text: "\\10FFFF", want: "\U0010FFFF"},
		{text: "a\\", want: "a\uFFFD"},
		{text: "a\x00b", want: "a\uFFFDb"},
		{text: "a\xffb", want: "a\uFFFDb"},
		{text: "\\\x00", want: "\uFFFD"},
	}

	for _, test := range tests {
		if got := estilo.Unescape(test.text); got != test.want {
			t.Errorf("estilo.Unescape(%q) = %q, want %q", test.text, got, test.want)
		}
	}
}

//nolint:paralleltest // testing.AllocsPerRun panics in a parallel test
func TestUnescapeWithoutEscapesDoesNotAllocate(t *testing.T) {
	allocations := testing.AllocsPerRun(100, func() {
		estilo.Unescape("main-color")
		estilo.Unescape("caf\u00e9-\u4e2d")
	})
	if allocations != 0 {
		t.Errorf("Unescape of text without escapes allocates %v times, want 0", allocations)
	}
}
