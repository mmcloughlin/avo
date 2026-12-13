//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
)

func main() {
	TEXT("Upper", NOSPLIT, "func(a *[32]byte, b, c *[16]byte)")
	Doc("Upper sets c to b, and the lower half of a to b.")
	a := Mem{Base: Load(Param("a"), GP64())}
	b := Mem{Base: Load(Param("b"), GP64())}
	c := Mem{Base: Load(Param("c"), GP64())}

	// Copy b to c while only the upper half of x is in use.
	x, y := YMM(), YMM()
	VMOVDQU(a, x)
	VMOVDQU(b, y.AsX()) // clears the upper half of its register
	VMOVDQU(y.AsX(), c)
	MOVOU(b, x.AsX()) // keeps the upper half of x
	VMOVDQU(x, a)
	VZEROUPPER()
	RET()

	Generate()
}
