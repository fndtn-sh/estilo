package estilo_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/fndtn-sh/estilo"
)

const (
	linearGrowth   = 8
	linearSlack    = 3
	linearAttempts = 3
)

//nolint:paralleltest // timings need the machine to themselves
func TestParseTimeGrowsLinearly(t *testing.T) {
	tests := []struct {
		name    string
		dialect func() *estilo.Dialect
		size    int
		source  func(size int) string
	}{
		{"url interpolations", estilo.SCSS, 2000, func(size int) string {
			return "a{b:" + strings.Repeat("url(#{", size)
		}},
		{"nested url interpolations", estilo.SCSS, 1000, func(size int) string {
			return "a{b:" + strings.Repeat(
				"url(#{",
				size,
			) + "a" + strings.Repeat(
				" b)}",
				size,
			) + "}"
		}},
		{"misplaced theme declarations", estilo.Tailwind, 5000, func(size int) string {
			return "@theme{" + strings.Repeat("a:b;", size) + "}"
		}},
		{"function declarations", estilo.SCSS, 5000, func(size int) string {
			return "@function f(){" + strings.Repeat("a:b;", size) + "}"
		}},
		{"invalid expressions", estilo.SCSS, 5000, func(size int) string {
			return strings.Repeat("a{b:) 1 +}", size)
		}},
		{"strings in interpolations", estilo.SCSS, 120, func(size int) string {
			return "a{b:" + strings.Repeat(`"#{`, size) + strings.Repeat("x ", size*50) +
				strings.Repeat(`}"`, size) + "}"
		}},
		{"unclosed if", estilo.SCSS, 4000, func(size int) string {
			return "a{b:" + strings.Repeat("if(", size)
		}},
		{"sass in if", estilo.SCSS, 600, func(size int) string {
			return "a{b:" + strings.Repeat("if(sass(", size) + "1 + " + strings.Repeat("))", size) +
				"}"
		}},
		{"named arguments", estilo.SCSS, 2000, func(size int) string {
			return "a{b:f(" + numberedNames("$a", ": 1, ", size) + ")}"
		}},
		{"parameters", estilo.SCSS, 2000, func(size int) string {
			return "@mixin f(" + numberedNames("$a", ", ", size) + "){}"
		}},
		{"configured variables", estilo.SCSS, 2000, func(size int) string {
			return `@use "a" with (` + numberedNames("$a", ": 1, ", size) + ");"
		}},
		{"values after blocks", estilo.CSS, 120, func(size int) string {
			return strings.Repeat("a:{", size) + strings.Repeat("x ", size*50) +
				strings.Repeat("} x", size)
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			small := fastestParse(test.source(test.size), test.dialect())
			large := fastestParse(test.source(test.size*linearGrowth), test.dialect())

			if large > small*linearGrowth*linearSlack {
				t.Errorf("%d times the input takes %v against %v", linearGrowth, large, small)
			}
		})
	}
}

func numberedNames(prefix, separator string, size int) string {
	var builder strings.Builder

	for index := range size {
		builder.WriteString(prefix + strconv.Itoa(index) + separator)
	}

	return builder.String()
}

func fastestParse(source string, dialect *estilo.Dialect) time.Duration {
	fastest := time.Duration(1<<63 - 1)

	for range linearAttempts {
		start := time.Now()

		estilo.Parse(source, dialect)

		fastest = min(fastest, time.Since(start))
	}

	return fastest
}
