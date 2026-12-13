package pass

import (
	"errors"
	"fmt"

	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

// Verify pass validates an avo file.
var Verify = Concat(
	InstructionPass(VerifyMemOperands),
)

// VerifyCalls rejects a virtual register that holds a value across a CALL. The
// callee may overwrite the register: ABI0 preserves none but the stack and base
// pointers. A callee with a convention of its own does not help, since the author
// cannot know which register avo allocates. So the value has to be kept in memory.
//
// Physical registers are up to the author, who may know that the callee preserves
// them, or returns a result in them.
//
// It requires liveness.
func VerifyCalls(fn *ir.Function) error {
	for _, i := range fn.Instructions() {
		if i.Opcode != "CALL" {
			continue
		}
		written := writtenBefore(i)
		n := 0
		for id := range i.LiveOut {
			// What nothing has written before the call cannot be lost.
			if id.IsVirtual() && written[id] {
				n++
			}
		}
		if n > 0 {
			return fmt.Errorf("function %s: CALL %s: %d virtual register(s) hold values needed after the call, which may overwrite them; save them to memory from AllocLocal before it and load them after", fn.Name, i.Operands[0].Asm(), n)
		}
	}
	return nil
}

// writtenBefore returns the registers that may have been written before i.
func writtenBefore(i *ir.Instruction) map[reg.ID]bool {
	written := map[reg.ID]bool{}
	seen := map[*ir.Instruction]bool{}
	visit := append([]*ir.Instruction{}, i.Pred...)
	for len(visit) > 0 {
		p := visit[len(visit)-1]
		visit = visit[:len(visit)-1]
		if seen[p] {
			continue
		}
		seen[p] = true
		for _, r := range p.OutputRegisters() {
			written[r.ID()] = true
		}
		visit = append(visit, p.Pred...)
	}
	return written
}

// VerifyMemOperands checks the instruction's memory operands.
func VerifyMemOperands(i *ir.Instruction) error {
	for _, op := range i.Operands {
		m, ok := op.(operand.Mem)
		if !ok {
			continue
		}

		if m.Base == nil {
			return errors.New("bad memory operand: missing base register")
		}

		if m.Index != nil && m.Scale == 0 {
			return errors.New("bad memory operand: index register with scale 0")
		}
	}
	return nil
}
