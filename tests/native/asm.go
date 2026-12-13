//go:build ignore

package main

import (
	"strconv"

	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

func main() {
	fill()
	copy32()
	weigh()
	Generate()
}

func fill() {
	TEXT("Fill", NOSPLIT, "func(dst []byte, v uint64)")
	Doc("Fill stores v over dst, whose length must be a positive multiple of 32.")
	d := Load(Param("dst").Base(), GP64())
	end := Load(Param("dst").Len(), GP64())
	v := Load(Param("v"), GP64())
	ADDQ(d, end)

	var store func(disp int)
	if Target() == "arm64" {
		store = func(disp int) {
			ARM64("STP (%0, %0), "+strconv.Itoa(disp)+"(%1)", []Op{v, d}, nil)
		}
	} else {
		x := XMM()
		MOVQ(v, x)
		PUNPCKLQDQ(x, x)
		store = func(disp int) { MOVOU(x, Mem{Base: d, Disp: disp}) }
	}
	Label("loop")
	store(0)
	store(16)
	ADDQ(U8(32), d)
	CMPQ(d, end)
	JB(LabelRef("loop"))
	RET()
}

func copy32() {
	TEXT("Copy32", NOSPLIT, "func(dst, src *byte, n int) (sum uint64)")
	Doc("Copy32 copies n > 0 blocks of 32 bytes and adds up their first words.")
	d := Load(Param("dst"), GP64())
	s := Load(Param("src"), GP64())
	n := Load(Param("n"), GP64())
	sum, t := GP64(), GP64()
	XORQ(sum, sum)
	Label("loop")
	MOVQ(Mem{Base: s}, t)
	ADDQ(t, sum)
	x, y := XMM(), XMM()
	if Target() == "arm64" {
		// s and d are both read and written.
		ARM64("FLDPQ.P 32(%0), (%F2, %F3)", []Op{s}, []Op{s, x, y})
		ARM64("FSTPQ.P (%F0, %F1), 32(%2)", []Op{x, y, d}, []Op{d})
	} else {
		// PREFETCHW 512(DI), which neither avo nor the Go assembler knows.
		Comment("PREFETCHW 512(DI)")
		MOVQ(d, reg.RDI)
		AMD64("BYTE $0x0f; BYTE $0x0d; BYTE $0x8f; LONG $512", []Op{reg.RDI}, nil)
		AMD64("MOVOU (%0), %1", []Op{s}, []Op{x})
		AMD64("MOVOU 16(%0), %1", []Op{s}, []Op{y})
		MOVOU(x, Mem{Base: d})
		MOVOU(y, Mem{Base: d, Disp: 16})
		ADDQ(U8(32), s)
		ADDQ(U8(32), d)
	}
	DECQ(n)
	JNE(LabelRef("loop"))
	Store(sum, ReturnIndex(0))
	RET()
}

func weigh() {
	TEXT("Weigh", NOSPLIT, "func(p *[2]uint64, w uint64) uint64")
	Doc("Weigh returns p[0] + w*p[1].")
	// None of these operands may share a register, though only sum is used
	// afterwards.
	w := Load(Param("w"), GP64())
	p := Load(Param("p"), GP64())
	a, b, sum := GP64(), GP64(), GP64()
	if Target() == "arm64" {
		ARM64("MOVD (%0), %2; MOVD 8(%0), %3; MUL %1, %3, %3; ADD %2, %3, %4", []Op{p, w}, []Op{a, b, sum})
	} else {
		AMD64("MOVQ (%0), %2; MOVQ 8(%0), %3; IMULQ %1, %3; LEAQ (%2)(%3*1), %4", []Op{p, w}, []Op{a, b, sum})
	}
	Store(sum, ReturnIndex(0))
	RET()
}
