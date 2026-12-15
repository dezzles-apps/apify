# Repository instructions

## Code generation

- Generate Go source with `github.com/dave/jennifer/jen`, following the existing processors. Do not assemble generated Go code using formatted strings or concatenation.

## Tests

- Store expected generated source and response bodies in `.golden` files under `processor/expected/`, rather than inline test variables. Use one file per expected generated object and group fixtures by scenario.
- Compare complete generated output against its golden fixture; reuse `assertGeneratedGolden` where appropriate. Keep behavioral assertions and test inputs in the tests.
- Run `go test ./...` and `go vet ./...` for Go changes.
