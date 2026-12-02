lint:
    golangci-lint run --allow-parallel-runners ./...

test:
    go test -race ./...

fuzz time="10m":
    go test -run '^$' -fuzz FuzzParse -fuzztime {{time}} .

ready: lint test
