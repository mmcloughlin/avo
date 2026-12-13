//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

func main() {
	TEXT("CallGo", 0, "func(x uint64, how int) uint64")
	Doc("CallGo returns x + goAdd(x, how).")
	NoLocalPointers()
	args, saved := AllocLocal(24), AllocLocal(8)
	x := Load(Param("x"), GP64())
	MOVQ(x, saved)
	MOVQ(x, args.Offset(0))
	MOVQ(Load(Param("how"), GP64()), args.Offset(8))
	CALL(LabelRef("·goAdd(SB)"))
	sum := GP64()
	MOVQ(args.Offset(16), sum)
	ADDQ(saved, sum)
	Store(sum, ReturnIndex(0))
	RET()

	TEXT("CallGoPointer", 0, "func(p *uint64, how int)")
	Doc("CallGoPointer calls goIncrement(p, how), and then adds 100 to *p.")
	Pragma("noescape") // so that p can point to the stack
	NoLocalPointers()
	args = AllocLocal(16)
	MOVQ(Load(Param("p"), GP64()), args.Offset(0))
	MOVQ(Load(Param("how"), GP64()), args.Offset(8))
	CALL(LabelRef("·goIncrement(SB)"))
	p := Load(Param("p"), GP64()) // again, as the stack may have moved
	ADDQ(U8(100), Mem{Base: p})
	RET()

	TEXT("CallGoNoLocals", 0, "func()")
	Doc("CallGoNoLocals calls goCollect. avo adds a local to save the base pointer.")
	CALL(LabelRef("·goCollect(SB)"))
	XORQ(reg.RBP, reg.RBP)
	RET()

	Generate()
}
