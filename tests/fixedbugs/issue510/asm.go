//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
	. "github.com/mmcloughlin/avo/reg"
)

func main() {
	// Each of these loads a value and then another. The allocator must not give
	// the second the register of the first, as the instruction needs both.
	vector("DecryptRound", "one round of AES decryption", AESDEC)
	vector("DecryptLastRound", "the last round of AES decryption", AESDECLAST)
	vector("SignB", "PSIGNB", PSIGNB)
	vector("SignW", "PSIGNW", PSIGNW)
	vector("SignD", "PSIGND", PSIGND)

	TEXT("CompareAndSwap", NOSPLIT, "func(p *uint64, old, new uint64) (swapped bool)")
	Doc("CompareAndSwap stores new to p if it holds old, and returns whether it did. It is not atomic.")
	Load(Param("old"), RAX)
	p := Load(Param("p"), GP64())
	n := Load(Param("new"), GP64())
	CMPXCHGQ(n, Mem{Base: p})
	swapped := GP8()
	SETEQ(swapped)
	Store(swapped, ReturnIndex(0))
	RET()

	Generate()
}

func vector(name, what string, op func(Op, Op)) {
	TEXT(name, NOSPLIT, "func(dst, src *[16]byte)")
	Doc(name + " applies " + what + " to dst and src.")
	dst := Load(Param("dst"), GP64())
	src := Load(Param("src"), GP64())
	x, y := XMM(), XMM()
	MOVOU(Mem{Base: dst}, x)
	MOVOU(Mem{Base: src}, y)
	op(y, x)
	MOVOU(x, Mem{Base: dst})
	RET()
}
