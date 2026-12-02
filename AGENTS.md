# estilo

Strict Go parser for CSS, SCSS and Tailwind CSS with exact byte offsets, in one package `estilo`. It only parses: it does not validate properties, compile Sass or evaluate expressions.

## Principles

- **The reference decides.** Input the dialect's reference rejects reports an error; input it accepts reports none. References: CSS Syntax Level 3 Editor's Draft (`w3c/csswg-drafts` `css-syntax-3/Overview.bs`), Dart Sass 1.108.2, Tailwind CSS 4.3.5. Read their source, not memory. Give deliberate strictness its reason in the golden header or in `testdata/css-parsing-tests/divergences.txt`.

## Commands

- Finish only when `just ready` and `GOTOOLCHAIN=go1.26.0 go test ./...` pass.
- Lint with `just lint`; a bare `golangci-lint run` without `--allow-parallel-runners` refuses to run beside another instance.
- `go test -run 'TestGoldens/^<dialect>$/^<name>$' -update .` rewrites one golden from the code's output; read the diff before keeping it.
- `go test -run TestCSSParsingTests -update .` rewrites `testdata/css-parsing-tests/divergences.txt`; give each new entry a reason in place of `unexplained`.
- Regenerate a vendored suite under `testdata/*/` only with the script and pins in that folder's `README.md`.

## Architecture

| What | Where |
| --- | --- |
| A new option shared by dialects | a `Dialect` field (`dialect.go`) or an `atRule` field, read by `tokenizer.go`, `customvalues.go`, `builder.go` or `atrules.go` |
| An at-rule's placement or block | the dialect's at-rule table: `cssAtRule` (`css.go`), `scssAtRule` (`scss.go`), `tailwindAtRule` (`tailwind.go`) |
| A check only one dialect makes | that dialect's grammar: `checkCharsets` (`css.go`), `checkSCSS` (`scss_*.go`), `checkTailwind` (`tailwind.go`) |
| A query on a parsed sheet | a `Sheet` method in `queries.go` |

- The shared tokenizer, builder and at-rule check vary by dialect only through `Dialect` and `atRule` fields, one behaviour per field; everything else goes in the dialect's grammar.
- Keep the public API to what a caller of the parser needs; dialect machinery stays unexported.

## Conventions

- Write doc comments only on the package clause and exported identifiers; leave every other comment out.

## Testing

- A fix adds a golden under `testdata/<dialect>/` that fails without it; the golden's header lines say why its output is right.
- Test through the public API in package `estilo_test`; put a test in a `*_internal_test.go` file only for an invariant `Parse` cannot reach, as `tokenizer_internal_test.go` does for the tokenizer's own errors.
