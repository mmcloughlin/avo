//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
)

func main() {
	TEXT("LowQuad", NOSPLIT, "func(in, out *[2]uint64)")
	Doc("LowQuad copies in[0] to out[0] and clears out[1].")
	in := Load(Param("in"), GP64())
	out := Load(Param("out"), GP64())

	// MOVQ clears the upper half of y, even though the allocator gives x and y
	// the same register, as x is not needed afterwards.
	x, y := XMM(), XMM()
	MOVOU(Mem{Base: in}, x)
	MOVQ(x, y)
	MOVOU(y, Mem{Base: out})
	RET()

	Generate()
}
