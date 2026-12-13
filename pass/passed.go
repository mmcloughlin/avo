package pass

import (
	"strings"

	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/reg"
)

// passedAfter returns, for each instruction, the physical registers that hold
// values after it which another function may read later. AllocateRegisters must not
// give them to virtual registers.
//
// Assembly functions can take arguments and return results in registers, but avo
// does not know which. So this takes a CALL to read all that the function has
// written to before, or that had a value it needed on entry. The same goes for RET
// in functions that are local to the file, with names ending in "<>". Others cannot
// return anything in registers, as Go expects results in memory.
//
// This is separate from liveness since it is only a possibility. It requires
// liveness.
func passedAfter(fn *ir.Function) map[*ir.Instruction]reg.MaskSet {
	is := fn.Instructions()
	before, after := map[*ir.Instruction]reg.MaskSet{}, map[*ir.Instruction]reg.MaskSet{}
	set := setBefore(is)
	local := strings.HasSuffix(fn.Name, "<>")
	for _, i := range is {
		before[i], after[i] = reg.NewEmptyMaskSet(), reg.NewEmptyMaskSet()
		if i.Opcode == "CALL" || i.IsTerminal && local {
			before[i].Update(set[i])
		}
	}
	for changes := true; changes; {
		changes = false
		for n := len(is) - 1; n >= 0; n-- {
			i := is[n]
			for _, s := range i.Succ {
				if s != nil {
					changes = after[i].Update(before[s]) || changes
				}
			}
			written := reg.NewMaskSetFromRegisters(i.OutputRegisters())
			changes = before[i].Update(after[i].Difference(written)) || changes
		}
	}
	return after
}

// setBefore returns the physical registers that may have been set before each
// instruction, by the function or by its caller.
func setBefore(is []*ir.Instruction) map[*ir.Instruction]reg.MaskSet {
	set := map[*ir.Instruction]reg.MaskSet{}
	for n, i := range is {
		set[i] = reg.NewEmptyMaskSet()
		if n == 0 {
			set[i] = physical(i.LiveIn)
		}
	}
	for changes := true; changes; {
		changes = false
		for _, i := range is {
			written := physical(reg.NewMaskSetFromRegisters(i.OutputRegisters()))
			for _, s := range i.Succ {
				if s != nil {
					changes = set[s].Update(set[i]) || changes
					changes = set[s].Update(written) || changes
				}
			}
		}
	}
	return set
}

// physical returns the physical registers in s.
func physical(s reg.MaskSet) reg.MaskSet {
	p := reg.NewEmptyMaskSet()
	for id, mask := range s {
		if id.IsPhysical() {
			p.Add(id, mask)
		}
	}
	return p
}
