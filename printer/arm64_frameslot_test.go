package printer

import (
	"testing"

	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
	"github.com/mmcloughlin/avo/x86"
)

// TestFrameSlotBase checks that only AllocLocal's pseudo SP makes a frame slot.
// The pseudo registers share one ID, so a check by ID would take a
// symbol-less FP, SB or PC operand for a slot too.
func TestFrameSlotBase(t *testing.T) {
	cases := []struct {
		base reg.Register
		want bool
	}{
		{reg.StackPointer, true},
		{reg.FramePointer, false},
		{reg.StaticBase, false},
		{reg.ProgramCounter, false},
		{reg.RSP, false},
		{reg.RAX, false},
	}
	for _, c := range cases {
		d, ok := frameSlot(operand.Mem{Base: c.base, Disp: 8})
		if ok != c.want || (ok && d != 8) {
			t.Errorf("frameSlot(8(%s)) = %d, %v; want slot=%v", c.base.Asm(), d, ok, c.want)
		}
	}
}

// TestPromotionFrameBounds checks that stack-slot promotion only treats
// displacements inside the function's frame as slots, without relying on
// checkFrameBounds to refuse the others. Past the frame, disp(SP) is the return
// address or a caller's argument, which a register that nothing in the function
// writes cannot stand in for.
func TestPromotionFrameBounds(t *testing.T) {
	cases := []struct {
		name     string
		disp     int
		promoted bool
	}{
		{"InFrame", 0, true},
		{"PastFrame", 8, false},
		{"Negative", -8, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fn := ir.NewFunction("slots")
			local := fn.AllocLocal(8)
			for _, disp := range []int{0, c.disp} { // one bad access refuses the good one too
				load, err := x86.MOVQ(local.Offset(disp), reg.RAX)
				if err != nil {
					t.Fatal(err)
				}
				fn.AddInstruction(load)
			}
			p := &arm64{cfg: Config{ARM64PromoteStackSlots: true}}
			if got := len(p.stackSlotPromotions(fn)) > 0; got != c.promoted {
				t.Errorf("promoted = %v; want %v", got, c.promoted)
			}
		})
	}
}
