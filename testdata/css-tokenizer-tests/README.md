# css-tokenizer-tests

`cases.jsonl` is generated from the npm package [`@rmenke/css-tokenizer-tests`](https://www.npmjs.com/package/@rmenke/css-tokenizer-tests) version 1.4.0 (upstream [romainmenke/css-tokenizer-tests](https://github.com/romainmenke/css-tokenizer-tests) commit `79fb2f7d6ef3315a0eedad24414c39a7dd6cc401`), 287 cases, MIT licensed (see `LICENSE`, taken from upstream commit `0db1d128d02f0e3e38c9271f377eb8d70f280813` because the package ships none).

Each line is `{"name", "input", "tokens": [{"type", "start", "end", "raw", "structured"}]}`, sorted by name. `start` and `end` are UTF-8 byte offsets into the raw `input`, converted from the corpus's UTF-16 `startIndex` and `endIndex`; every other field is copied unchanged.

Regenerate:

```sh
dir=$(mktemp -d)
(cd "$dir" && npm pack @rmenke/css-tokenizer-tests@1.4.0 && tar -xzf rmenke-css-tokenizer-tests-1.4.0.tgz)
bun testdata/css-tokenizer-tests/convert.ts "$dir/package"
```
