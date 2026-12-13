//go:build ignore

package main

import (
	. "github.com/mmcloughlin/avo/build"
	. "github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

func main() {
	TEXT("Restored", 0, "func(x uint64) uint64")
	Doc("Restored returns x + 1, and calls goBlock after using the base pointer register.")
	frame := AllocLocal(8)
	MOVQ(reg.RBP, frame)
	MOVQ(Load(Param("x"), GP64()), reg.RBP)
	INCQ(reg.RBP)
	Store(reg.RBP, ReturnIndex(0))
	MOVQ(frame, reg.RBP)
	CALL(LabelRef("·goBlock(SB)"))
	RET()

	Generate()
}
