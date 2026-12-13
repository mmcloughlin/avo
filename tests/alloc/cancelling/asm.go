//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
	. "github.com/mmcloughlin/avo/reg"
)

func main() {
	legacy("SubW", PHSUBW)
	legacy("SubSW", PHSUBSW)
	legacy("SubD", PHSUBD)
	vex("VSubW", VPHSUBW)
	vex("VSubSW", VPHSUBSW)
	vex("VSubD", VPHSUBD)
	Generate()
}

// load starts a function that loads x. It then uses another register, for which the
// allocator must not take that of x.
func load(name string) (dst Register, x VecVirtual) {
	TEXT(name, NOSPLIT, "func(dst, x, other *[16]byte)")
	Doc(name + " subtracts neighboring elements of x, and sets dst to the result XOR other.")
	dst = Load(Param("dst"), GP64())
	p := Load(Param("x"), GP64())
	q := Load(Param("other"), GP64())
	x = XMM()
	MOVOU(Mem{Base: p}, x)
	other := XMM()
	MOVOU(Mem{Base: q}, other)
	MOVOU(other, Mem{Base: dst})
	return dst, x
}

// finish sets dst to its value XOR y.
func finish(dst, y Register) {
	other := XMM()
	MOVOU(Mem{Base: dst}, other)
	PXOR(y, other)
	MOVOU(other, Mem{Base: dst})
	RET()
}

func legacy(name string, op func(_, _ Op)) {
	dst, x := load(name)
	op(x, x)
	finish(dst, x)
}

func vex(name string, op func(_, _, _ Op)) {
	dst, x := load(name)
	y := XMM()
	op(x, x, y)
	finish(dst, y)
}
