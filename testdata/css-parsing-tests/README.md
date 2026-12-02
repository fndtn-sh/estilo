# css-parsing-tests

The syntax fixtures from [SimonSapin/css-parsing-tests](https://github.com/SimonSapin/css-parsing-tests) at commit `203ce36bffd617db7f118c551e32794561fb273d`, copied unchanged. CC0 licensed (see `LICENSE`). `README.rst` is the upstream description of the file format. The color, An+B and `stylesheet_bytes.json` fixtures are not vendored.

Regenerate:

```sh
sha=203ce36bffd617db7f118c551e32794561fb273d
for f in component_value_list.json one_component_value.json declaration_list.json one_declaration.json rule_list.json one_rule.json stylesheet.json blocks_contents.json LICENSE README.rst; do
  gh api "repos/SimonSapin/css-parsing-tests/contents/$f?ref=$sha" -H 'Accept: application/vnd.github.raw' > "testdata/css-parsing-tests/$f"
done
```
