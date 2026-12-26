//go:build ignore

package main

import . "github.com/mmcloughlin/avo/build"

func main() {
	// Use the comma-separated syntax of a +build line. This constraint
	// applies to both the assembly and its Go declaration.
	ConstraintExpr("amd64,!purego")

	TEXT("Double", NOSPLIT, "func(x uint64) uint64")
	Doc("Double returns twice x.")
	x := Load(Param("x"), GP64())
	ADDQ(x, x)
	Store(x, ReturnIndex(0))
	RET()
	Generate()
}
