package estilo

// SCSS returns a new dialect of SCSS as Dart Sass 1.108.2 parses it. It checks the syntax of
// expressions, at-rule preludes and selectors without evaluating them.
func SCSS() *Dialect {
	return &Dialect{
		TopLevelSemicolons: true,
		LineComments:       true,
		Interpolation:      true,
		Variables:          true,
		URLFunctions:       true,
		TrailingEscapes:    true,
		Flags:              []string{"important", defaultFlag, "global"},
		NestedProperties:   true,
		PropertyHacks:      true,
		atRules:            scssAtRule,
		grammar:            checkSCSS,
	}
}

func scssAtRule(name string) atRule {
	switch unescaped := Unescape(name); unescaped {
	case "use", "forward":
		return atRule{
			block:        blockForbidden,
			placement:    placedAtTopLevel,
			order:        orderLeading,
			plainStrings: true,
		}
	case "charset":
		return atRule{plainStrings: true}
	case importName, "return", "debug", "warn", "error", "extend":
		return atRule{
			block:        blockForbidden,
			order:        orderOrdinary,
			plainStrings: unescaped == importName,
		}
	case "content":
		return atRule{block: blockForbidden, inDeclarations: true, order: orderOrdinary}
	case "include":
		return atRule{inDeclarations: true, order: orderOrdinary}
	case "mixin", "at-root":
		return atRule{block: blockRequired, order: orderOrdinary}
	case "if", "else", "each", "for", "while", "media", supportsName, "-moz-document":
		return atRule{block: blockRequired, contents: contentsInherited, order: orderOrdinary}
	default:
		if equalFoldASCII(unescaped, "function") {
			return atRule{order: orderOrdinary, rawDeclarations: []string{"result"}}
		}

		return atRule{order: orderOrdinary}
	}
}
