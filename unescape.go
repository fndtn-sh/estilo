package estilo

import (
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxHexDigits = 6
	hexBase      = 16
)

// Unescape decodes the CSS escapes of an identifier, turning NUL and invalid UTF-8 into U+FFFD.
func Unescape(text string) string {
	if strings.IndexByte(text, '\\') < 0 && strings.IndexByte(text, 0) < 0 &&
		utf8.ValidString(text) {
		return text
	}

	var builder strings.Builder
	builder.Grow(len(text) + utf8.UTFMax)

	for index := 0; index < len(text); {
		codePoint, size := codePointAt(text, index)
		end := index + size

		if codePoint == '\\' {
			codePoint, end = decodeEscape(text, index)
		}

		builder.WriteRune(codePoint)

		index = end
	}

	return builder.String()
}

func decodeEscape(text string, start int) (rune, int) {
	index := start + 1
	if index >= len(text) {
		return utf8.RuneError, index
	}

	if !isHexDigit(text[index]) {
		codePoint, size := codePointAt(text, index)

		return codePoint, index + size
	}

	value := 0

	digitsEnd := min(index+maxHexDigits, len(text))
	for ; index < digitsEnd && isHexDigit(text[index]); index++ {
		value = value*hexBase + strings.IndexByte("0123456789abcdef", text[index]|asciiCaseBit)
	}

	end := index + whitespaceLength(text, index)

	if value == 0 || value > utf8.MaxRune || !utf8.ValidRune(rune(value)) {
		return utf8.RuneError, end
	}

	return rune(value), end
}

func namesInclude(names []string, name string) bool {
	if len(names) == 0 {
		return false
	}

	name = Unescape(name)

	return slices.ContainsFunc(names, func(candidate string) bool {
		return equalFoldASCII(candidate, name)
	})
}

func equalFoldASCII(left, right string) bool {
	if len(left) != len(right) {
		return false
	}

	for index := range len(left) {
		if asciiLower(rune(left[index])) != asciiLower(rune(right[index])) {
			return false
		}
	}

	return true
}

func asciiLower(char rune) rune {
	if char < 'A' || char > 'Z' {
		return char
	}

	return char + 'a' - 'A'
}

func unvendor(name string) string {
	if len(name) < len("-a") || name[0] != '-' || name[1] == '-' {
		return name
	}

	_, rest, found := strings.Cut(name[len("-a"):], "-")
	if !found {
		return name
	}

	return rest
}
