package pass

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mmcloughlin/avo/ir"
)

// VerifyLocalPointers rejects functions with locals that use CALL, but do not
// declare that the locals hold no pointers. The program would crash if the stack
// grew or the garbage collector ran during the call.
//
// Calls of functions in this file that are NOSPLIT, and call nothing themselves,
// are fine.
func VerifyLocalPointers(f *ir.File) error {
	calls := func(i *ir.Instruction) bool { return i.Opcode == "CALL" }
	symbol := func(name string) string {
		return strings.TrimSuffix(strings.TrimPrefix(name, "·"), "<>")
	}

	leaf := map[string]bool{} // by operand of CALL
	for _, fn := range f.Functions() {
		if fn.Attributes.NOSPLIT() && !slices.ContainsFunc(fn.Instructions(), calls) {
			for _, format := range []string{"%s(SB)", "·%s(SB)", "%s<>(SB)", "·%s<>(SB)"} {
				leaf[fmt.Sprintf(format, symbol(fn.Name))] = true
			}
		}
	}
	for _, fn := range f.Functions() {
		if fn.LocalSize == 0 || fn.NoLocalPointers {
			continue
		}
		for _, i := range fn.Instructions() {
			if calls(i) && !leaf[i.Operands[0].Asm()] {
				return fmt.Errorf("function %s: CALL %s: the program may crash during the call, because it does not know whether memory from AllocLocal holds pointers; if it holds none, use NoLocalPointers", fn.Name, i.Operands[0].Asm())
			}
		}
	}
	return nil
}
