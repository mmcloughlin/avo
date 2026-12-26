// Package buildtags demonstrates how to select between assembly and Go
// implementations with build constraints.
package buildtags

//go:generate go run asm.go -out double.s -stubs stub.go
