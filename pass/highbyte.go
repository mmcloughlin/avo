package pass

import (
	"fmt"

	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

// The registers AH, CH, DH and BH cannot be used in an instruction with a REX
// prefix: their encodings then mean SPL, BPL, SIL and DIL. Go's assembler does not
// report that, so it would silently use a byte of the stack pointer instead of AH.
//
// An instruction needs the prefix for registers R8 to R15, also in an address, for
// the low bytes of SP, BP, SI and DI, and for a 64-bit operand.

// numHighBytes is the number of registers that have a high byte. They come first.
const numHighBytes = 4

// isHighByte reports whether op is the high byte of a register.
func isHighByte(op operand.Op) bool {
	r, ok := op.(reg.Register)
	return ok && r.Kind() == reg.KindGP && r.Mask() == reg.S8H.Mask()
}

// highByteRegisters returns the general-purpose registers in the operands of i, and
// the number of physical registers, from the first, that each can be allocated
// along with a high byte. It returns nothing if i uses no high byte.
func highByteRegisters(i *ir.Instruction) map[reg.Register]reg.Index {
	limits := map[reg.Register]reg.Index{}
	high := false
	for _, op := range i.Operands {
		high = high || isHighByte(op)
		for _, r := range operand.Registers(op) {
			switch {
			case r.Kind() != reg.KindGP:
			case r.Size() == 1:
				limits[r] = numHighBytes
			default:
				limits[r] = 8
			}
		}
	}
	if !high {
		return nil
	}
	return limits
}

// separateHighBytes keeps virtual registers away from the physical ones that have no
// high byte, if i uses that, or that cannot be encoded along with one.
func separateHighBytes(i *ir.Instruction, as map[reg.Kind]*Allocator) {
	for r, limit := range highByteRegisters(i) {
		if !r.ID().IsVirtual() {
			continue
		}
		for _, p := range reg.GeneralPurpose.Registers() {
			if p.PhysicalIndex() >= limit {
				as[reg.KindGP].AddInterference(r.ID(), p.ID())
			}
		}
	}
}

// VerifyHighBytes rejects instructions that combine a high byte with something that
// cannot be encoded along with it. Register allocation avoids that where it can, but
// physical registers and 64-bit operands are up to the author.
func VerifyHighBytes(fn *ir.Function) error {
	for _, i := range fn.Instructions() {
		limits := highByteRegisters(i)
		if limits == nil {
			continue
		}
		for r, limit := range limits {
			if p := reg.ToPhysical(r); p != nil && p.PhysicalIndex() >= limit {
				return fmt.Errorf("function %s: %s: cannot be encoded with both the high byte of a register and %s", fn.Name, i.Opcode, r.Asm())
			}
		}
		for _, op := range i.Operands {
			if operand.IsR64(op) {
				return fmt.Errorf("function %s: %s: cannot be encoded with both the high byte of a register and a 64-bit operand; use a 32-bit one, as that clears the upper half too", fn.Name, i.Opcode)
			}
		}
	}
	return nil
}
