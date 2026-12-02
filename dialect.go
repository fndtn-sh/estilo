package estilo

// Dialect describes how a style language reads differently from CSS Syntax Level 3. The zero
// value reads CSS with nesting and checks no at-rules; CSS, SCSS and Tailwind return the
// presets, which also check where each at-rule stands and the dialect's own grammar. Changing a
// field of a preset keeps those checks.
type Dialect struct {
	// TopLevelDeclarations reads name: value; outside any rule as a declaration.
	TopLevelDeclarations bool
	// TopLevelSemicolons ends a top-level statement at a ;, as a block does.
	TopLevelSemicolons bool
	// WildcardProperties reads a custom property name ending in *, such as --color-*.
	WildcardProperties bool
	// LineComments reads // through the end of the line as a comment.
	LineComments bool
	// Interpolation reads #{…} in selectors, names, values, preludes, strings and url(…).
	Interpolation bool
	// Variables reads $name as a variable and $name: value; as a declaration in any block.
	Variables bool
	// URLFunctions reads a url( whose contents are not an unquoted URL as a function.
	URLFunctions bool
	// TrailingEscapes reads a \ that ends the source as U+FFFD, without an error.
	TrailingEscapes bool
	// Flags lists the names a ! may put after a value; nil means important alone.
	Flags []string
	// NestedProperties reads font: { family: x } as a declaration with a block.
	NestedProperties bool
	// PropertyHacks reads a name after *, ., : or #, such as *zoom, as a property.
	PropertyHacks bool

	atRules func(name string) atRule
	grammar func(sheet *Sheet) []Error
}

const (
	importName   = "import"
	supportsName = "supports"
)

type atRule struct {
	within          []string
	rawDeclarations []string
	order           ordering
	statementOrder  ordering
	block           presence
	contents        blockContents
	ruleContents    blockContents
	placement       placement
	inDeclarations  bool
	plainStrings    bool
}

type presence uint8

const (
	blockOptional presence = iota
	blockRequired
	blockForbidden
)

type blockContents uint8

const (
	contentsMixed blockContents = iota
	contentsInherited
	contentsDeclarations
	contentsRules
)

type placement uint8

const (
	placedAnywhere placement = iota
	placedOutsideStyleRules
	placedAtTopLevel
	placedFirst
)

type ordering int

const (
	unordered ordering = iota
	orderOrdinary
	orderInterleaved
	orderLeading
)
