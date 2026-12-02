package estilo

import "strings"

const (
	charsetStart        = `@charset "`
	charsetEnd          = `";`
	charsetSniffedBytes = 1024
	lastASCII           = 0x7f
)

// CSS returns a new dialect of current CSS: the CSS Syntax Level 3 Editor's Draft with nesting,
// checking the at-rules of the CSS modules.
func CSS() *Dialect {
	return &Dialect{atRules: cssAtRule, grammar: checkCharsets}
}

//nolint:cyclop // a lookup table: one case per kind of at-rule, no logic
func cssAtRule(name string) atRule {
	switch strings.Map(asciiLower, Unescape(name)) {
	case "charset":
		return atRule{block: blockForbidden, placement: placedFirst}
	case importName:
		return atRule{block: blockForbidden, placement: placedAtTopLevel, order: orderLeading + 1}
	case "namespace":
		return atRule{block: blockForbidden, placement: placedAtTopLevel, order: orderLeading}
	case "layer":
		return atRule{
			contents:       contentsInherited,
			order:          orderOrdinary,
			statementOrder: orderInterleaved,
		}
	case "media", supportsName, "container", "starting-style":
		return atRule{block: blockRequired, contents: contentsInherited, order: orderOrdinary}
	case "scope":
		return atRule{block: blockRequired, order: orderOrdinary}
	case "supports-condition":
		return atRule{block: blockRequired}
	case "font-face", "font-palette-values", "counter-style", "color-profile", "view-transition",
		"position-try", "page", "font-feature-values":
		return atRule{
			block:     blockRequired,
			contents:  contentsDeclarations,
			placement: placedOutsideStyleRules,
			order:     orderOrdinary,
		}
	case "top-left-corner", "top-left", "top-center", "top-right", "top-right-corner",
		"bottom-left-corner", "bottom-left", "bottom-center", "bottom-right",
		"bottom-right-corner", "left-top", "left-middle", "left-bottom", "right-top",
		"right-middle", "right-bottom":
		return atRule{
			block:    blockRequired,
			contents: contentsDeclarations,
			within:   []string{"page"},
		}
	case "stylistic", "historical-forms", "styleset", "character-variant", "swash", "ornaments",
		"annotation":
		return atRule{
			block:    blockRequired,
			contents: contentsDeclarations,
			within:   []string{"font-feature-values"},
		}
	case "property":
		return atRule{
			contents:  contentsDeclarations,
			placement: placedOutsideStyleRules,
			order:     orderOrdinary,
		}
	case "keyframes":
		return atRule{
			block:        blockRequired,
			contents:     contentsRules,
			ruleContents: contentsDeclarations,
			placement:    placedOutsideStyleRules,
			order:        orderOrdinary,
		}
	case "custom-media":
		return atRule{
			block:     blockForbidden,
			placement: placedOutsideStyleRules,
			order:     orderOrdinary,
		}
	default:
		return atRule{}
	}
}

func checkCharsets(sheet *Sheet) []Error {
	var errors []Error

	for node := range sheet.All() {
		if node.Kind != AtRuleNode || node.Block != nil ||
			!equalFoldASCII(
				Unescape(sheet.Source[node.Name.Start+len("@"):node.Name.End]),
				"charset",
			) {
			continue
		}

		if !isEncodingDeclaration(sheet.Text(node.Span), node.End-sheet.Within.Start) {
			errors = append(errors, Error{Span: node.Span, Code: ErrInvalidRule})
		}
	}

	return errors
}

func isEncodingDeclaration(text string, end int) bool {
	label, ok := strings.CutPrefix(text, charsetStart)
	if !ok || end > charsetSniffedBytes {
		return false
	}

	label, ok = strings.CutSuffix(label, charsetEnd)
	if !ok {
		return false
	}

	for index := range len(label) {
		if label[index] == '"' || label[index] > lastASCII {
			return false
		}
	}

	return true
}
