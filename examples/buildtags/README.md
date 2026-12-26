# Build tags

[`asm.go`](asm.go) uses `ConstraintExpr("amd64,!purego")` to put
`//go:build amd64 && !purego` on both [the assembly](double.s) and
[its declaration](stub.go). The comma in the input means AND, using
the older `// +build` syntax.

[`fallback.go`](fallback.go) uses the inverse condition,
`!amd64 || purego`. This gives other architectures a Go implementation
and lets amd64 users disable assembly with `-tags purego`.

Regenerate the files and test both configurations from this directory:

```sh
go generate
go test
go test -tags purego
```

On amd64, compare `go list -f '{{.GoFiles}} {{.SFiles}}'` with
`go list -tags purego -f '{{.GoFiles}} {{.SFiles}}'` to see which
files each build selects.
