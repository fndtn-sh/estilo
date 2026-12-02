# sass-spec

SCSS fixtures generated from [sass/sass-spec](https://github.com/sass/sass-spec) at commit `14072299837bd24f64a7a9c210f3350e2906c142` (the repository has no current tags), MIT licensed (see `LICENSE`, copied from that commit). Each spec was run through the npm packages [`sass`](https://www.npmjs.com/package/sass) 1.108.2 (Dart Sass, the reference) and [`sass-parser`](https://www.npmjs.com/package/sass-parser) 0.5.6 (the same parser without the compiler).

| File | Rows | Each line |
| --- | --- | --- |
| `accept.jsonl` | 12,441 | `{"spec", "input"}`: SCSS that Dart Sass parses without error |
| `reject.jsonl` | 399 | `{"spec", "input", "message"}`: SCSS whose `input.scss` fails in Dart Sass's parse phase; `message` is the first line of Dart Sass's error |

`sassspec_test.go` requires no error on every accept row and at least one error on every reject row.

`spec` is the path relative to sass-spec's `spec/` directory, with an HRX archive read as the directory of the same name. `input` is the file's exact text. Rows are sorted by `spec`.

## Which specs count

Of the 14,513 spec directories, the generator skips:

- 419 indented specs (`input.sass`);
- 8 specs marked `:todo` for dart-sass in `options.yml` (none are `:ignore_for`);
- 192 specs that contain a `.css` or `.sass` file other than an expected output: plain-CSS imports and indented partials;
- 8 specs whose `input.scss` is not valid UTF-8 (all expect errors).

Each of the remaining 13,886 specs is compiled with `sass.compileString`, using its `input.scss` as `url` and the extracted `spec/` tree as load path, as sass-spec's own runner does (`sass --load-path=spec input.scss`).

**Accept.** The 11,481 specs that expect success (`output-dart-sass.css`, else `output.css`) and compile, plus the 960 distinct `.scss` files those compilations loaded: each loaded file was parsed without error. A loaded file's `spec` is its own path, such as `core_functions/color/_utils.scss` or `directives/use/member/_other.scss`. No success spec fails to compile and no error spec compiles.

**Reject.** A spec that expects an error (`error-dart-sass`, else `error`) is a reject row when all of these hold:

1. `sass.compileString` fails and the error's span is in `input.scss`, not in a loaded file;
2. the compiler never reaches evaluation: the same input with `$estilo-probe: estilo-probe();` prepended, where `estilo-probe()` is a host function, fails without calling it;
3. `sass-parser` rejects `input.scss` with the same first-line message.

The 2,006 error specs that are not rows:

| Count | Why |
| --- | --- |
| 1,911 | sass-parser accepts the input: an evaluation error (undefined names, argument checks, selector re-parsing, module errors) |
| 59 | the error is in a loaded file; `input.scss` itself parses |
| 21 | both fail with the same message, but the compiler reaches evaluation: selector errors, which Dart Sass raises when it re-parses the selector at evaluation while sass-parser parses selectors eagerly. Examples: `css/selector/parent/error/non_initial` and `libsass/base-level-parent/root/basic-prefix` (`"&" may only used at the beginning of a compound selector.`), `parser/selector/error/empty_placeholder` (`Expected identifier.`), `css/selector/attribute/error/modifier/digit` (`expected "]".`) |
| 15 | both fail, with different messages. 12 are parse-phase errors in the compiler where sass-parser, parsing the selector eagerly, fails at another point, such as `libsass-closed-issues/issue_1484` (compiler `expected end of rule.`, sass-parser `expected selector.`) and `css/function/error/result/style_rule/characters` (`expected "{".` against `Expected identifier.`); 3 are evaluation errors: `css/keyframes/error/escaped_exponent`, `css/selector/reference_combinator`, `libsass-closed-issues/issue_2175` |

The other direction: 39 accept rows are rejected by sass-parser, again because of eager selector parsing. Dart Sass accepts them and is the reference. They are repeated or leading combinators (`css/selector/combinator/middle/multiple/whitespace`, `non_conformant/scss/weird-selectors`), `@keyframes` percentages (`css/keyframes/selector/percentage/int`), trailing commas in selectors (`non_conformant/misc/trailing_comma_in_selector`), and an interpolated unknown at-rule name (`css/unknown_directive/name_interpolation`).

## What the inputs contain

- They are compiled with `Logger.silent`. 144 accept rows emit an `import` deprecation, 158 `global-builtin`, 94 `bogus-combinators`, 75 `slash-div`, and others; all still compile.
- 7,297 accept rows `@use` a built-in `sass:` module, and 1,337 `@use` or `@forward` a file of the spec.
- 183 rows contain CR (150 accept, 33 reject), 2 contain FF, 1 starts with U+FEFF (`libsass/unicode-bom/utf-8`), 20 contain other non-ASCII text, and 31 accept rows are empty (30 loaded files and the spec `non_conformant/scss/css_empty_rule`).

## Regenerate

```sh
dir=$(mktemp -d)
git init -q "$dir/sass-spec"
git -C "$dir/sass-spec" fetch -q --depth 1 https://github.com/sass/sass-spec.git 14072299837bd24f64a7a9c210f3350e2906c142
git -C "$dir/sass-spec" checkout -q FETCH_HEAD
mkdir "$dir/npm"
(cd "$dir/npm" && npm init -y > /dev/null && npm install --save-exact sass@1.108.2 sass-parser@0.5.6)
bun testdata/sass-spec/generate.ts "$dir/sass-spec" "$dir/npm"
rm -rf "$dir"
```

The generator refuses other `sass` or `sass-parser` versions, rewrites `accept.jsonl` and `reject.jsonl`, and prints as JSON the counts in "Which specs count" and every disagreement; the numbers in "What the inputs contain" were measured separately. It needs a bun with `Bun.YAML` (tested with 1.4.4) and takes about 10 seconds.
