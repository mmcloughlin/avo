//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
	. "github.com/mmcloughlin/avo/reg"
)

func main() {
	TEXT("CRC", NOSPLIT, "func(p *[14]byte) uint32")
	Doc("CRC returns the CRC-32C of the bytes at p, each from another register, without the final inversion.")
	p := Load(Param("p"), R15)
	// The destination matters: with R8 or later, the encoding would be right.
	MOVL(I32(-1), EAX)
	bytes := []Register{CL, DL, BL, BPB, SIB, DIB, R8B, R9B, R10B, R11B, R12B, R13B, R14B}
	for i, r := range bytes {
		MOVB(Mem{Base: p, Disp: i}, r)
	}
	for _, r := range bytes {
		CRC32B(r, EAX)
	}
	CRC32B(Mem{Base: p, Disp: len(bytes)}, EAX)
	Store(EAX, ReturnIndex(0))
	RET()
	Generate()
}
