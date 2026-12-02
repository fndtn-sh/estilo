# estilo

A strict Go parser for CSS, SCSS and Tailwind CSS that gives tools such as linters and formatters a tree with exact byte offsets.

[![Go Reference](https://pkg.go.dev/badge/github.com/fndtn-sh/estilo.svg)](https://pkg.go.dev/github.com/fndtn-sh/estilo)
[![CI](https://github.com/fndtn-sh/estilo/actions/workflows/ci.yml/badge.svg)](https://github.com/fndtn-sh/estilo/actions/workflows/ci.yml)

Each dialect follows its reference, read from source: the CSS Syntax Level 3 Editor's Draft, Dart Sass 1.108.2 and Tailwind CSS 4.3.5. CSS and SCSS are checked against vendored conformance suites, Tailwind against golden tests. Input the reference rejects reports an error. Input it accepts reports none, except where estilo is deliberately stricter so that a sheet without errors is valid in every dialect, such as a `]` that closes nothing, which Tailwind accepts. Parsing never fails: it returns the tree with a sorted list of errors, and it can read a window of a larger file, such as the body of a `<style>` element, keeping offsets in that file.

estilo checks syntax only. It does not validate properties, compile Sass or evaluate expressions, and it has no dependencies outside the standard library.

## Install

```sh
go get github.com/fndtn-sh/estilo@latest
```

estilo supports the two latest Go releases, 1.26 and 1.27.

## Usage

```go
sheet := estilo.Parse(`.card {
  color: red;
  &:hover { color: blue !important }
}
@import "theme.css";`, estilo.CSS())

for node := range sheet.All() {
	fmt.Printf("%s %q %q\n", node.Kind, sheet.Text(node.Name), sheet.PreludeText(node))
}

for _, found := range sheet.Errors {
	fmt.Printf("%s %q\n", found.Code, sheet.Text(found.Span))
}
```

```text
rule "" ".card"
declaration "color" "red"
rule "" "&:hover"
declaration "color" "blue"
at-rule "@import" "\"theme.css\""
misplaced-at-rule "@import \"theme.css\";"
```

The [package documentation](https://pkg.go.dev/github.com/fndtn-sh/estilo) covers the rest: windows of a host file, function calls, class selectors and the error codes.

## License

MIT, see [LICENSE](LICENSE). The conformance suites under `testdata/` keep their own licenses; see [NOTICES.md](NOTICES.md).
