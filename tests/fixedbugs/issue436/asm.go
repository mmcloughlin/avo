//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
)

func main() {
	TEXT("Moves", NOSPLIT, "func(x uint64, p *[4]uint32, out *[3][2]uint64)")
	Doc("Moves stores 32 bits from memory and from a register to out, and 32 bits to p[2] and out[2][0].")
	p := Mem{Base: Load(Param("p"), GP64())}
	out := Mem{Base: Load(Param("out"), GP64())}
	x := Load(Param("x"), GP64())
	v := XMM()
	MOVL(p, v)
	MOVOU(v, out)
	MOVQ(x, v)
	MOVL(v, p.Offset(8))
	r := GP64()
	MOVL(v, r.As32())
	MOVQ(r, out.Offset(32))
	low := GP64()
	MOVQ(x, low)
	MOVL(low.As32(), v)
	MOVOU(v, out.Offset(16))
	RET()

	TEXT("Pair", NOSPLIT, "func(x, y uint32) (a, b uint32)")
	Doc("Pair returns x and y. It stores a last, which must not change b.")
	a, b := XMM(), XMM()
	Load(Param("x"), a)
	Load(Param("y"), b)
	Store(b, Return("b"))
	Store(a, Return("a"))
	RET()

	Generate()
}
