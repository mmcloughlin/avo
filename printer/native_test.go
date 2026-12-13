package printer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/printer"
	"github.com/mmcloughlin/avo/reg"
)

func TestNative(t *testing.T) {
	t.Run("ARM64", func(t *testing.T) {
		out := Print(t, foldContext(func(ctx *build.Context) {
			ctx.ARM64("FLDPQ (%0), (%F1, %F2)", []operand.Op{reg.RDI}, []operand.Op{reg.X2, reg.X3})
			ctx.ARM64("VEOR %0.B16, %1.B16, %1.B16", []operand.Op{reg.X2, reg.X3}, []operand.Op{reg.X3})
			ctx.ARM64("CMP $8, %0; CSEL LO, %0, %1, %2", []operand.Op{reg.RAX, reg.RBX}, []operand.Op{reg.RCX})
		}), printer.NewARM64Asm)
		expectLines(t, out, []string{
			"FLDPQ (R6), (F2, F3)", "VEOR V2.B16, V3.B16, V3.B16", "CMP $8, R0\n", "CSEL LO, R0, R3, R1",
		}, nil)
	})
	t.Run("AMD64", func(t *testing.T) {
		out := Print(t, foldContext(func(ctx *build.Context) {
			ctx.MOVQ(reg.RAX, reg.RBX)
			ctx.AMD64("MOVQ (%0), %1", []operand.Op{reg.RBX}, []operand.Op{reg.RAX})
		}), printer.NewGoAsm)
		expectLines(t, out, []string{"MOVQ AX, BX\n MOVQ (BX), AX\n RET"}, nil)
	})
	for _, c := range []struct {
		name    string
		add     func(*build.Context)
		printer printer.Builder
	}{
		{"ARM64OnAMD64", func(ctx *build.Context) { ctx.ARM64("NOOP", nil, nil) }, printer.NewGoAsm},
		{"AMD64OnARM64", func(ctx *build.Context) { ctx.AMD64("PAUSE", nil, nil) }, printer.NewARM64Asm},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := foldContext(c.add).Result()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := c.printer(printer.NewDefaultConfig()).Print(f); err == nil {
				t.Error("printed an instruction for another architecture")
			}
		})
	}
	// A native instruction may write flags, so nothing may read older ones
	// after it.
	t.Run("FlagsAcross", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("a branch read flags from before a native instruction")
			}
		}()
		Print(t, foldContext(func(ctx *build.Context) {
			ctx.CMPQ(reg.RAX, reg.RBX)
			ctx.ARM64("ADDS $1, %0, %1", []operand.Op{reg.RAX}, []operand.Op{reg.RAX})
			ctx.JEQ(operand.LabelRef("end"))
			ctx.Label("end")
		}), printer.NewARM64Asm)
	})
	// Nor may it miss a load of a constant that a native instruction replaced.
	t.Run("ConstantWindow", func(t *testing.T) {
		out := Print(t, foldContext(func(ctx *build.Context) {
			ctx.MOVQ(operand.U32(3), reg.RCX)
			ctx.ARM64("ADD $1, %0, %0", []operand.Op{reg.RCX}, []operand.Op{reg.RCX})
			ctx.SHLXQ(reg.RCX, reg.RAX, reg.RBX)
		}), printer.NewARM64Asm)
		expectLines(t, out, []string{"LSL R1, R0, R3"}, []string{"LSL $3"})
	})
}

// TestNativeScratchVector checks that nothing may be kept in V31, which the
// lowering of POPCNTQ overwrites, whether the program names it or the allocator
// picks it.
func TestNativeScratchVector(t *testing.T) {
	for _, c := range []struct {
		name string
		vecs int // virtual vector registers in use at once
		phys reg.Register
		ok   bool
	}{
		{"V30", 0, reg.X30, true},
		{"V31", 0, reg.X31, false},
		{"31Vectors", 31, nil, true},
		{"32Vectors", 32, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f, err := foldContext(func(ctx *build.Context) { keepOverPOPCNTQ(ctx, c.vecs, c.phys) }).Result()
			if err != nil {
				t.Fatal(err)
			}
			if err := pass.Compile.Execute(f); err != nil {
				t.Fatal(err)
			}
			defer func() {
				r := recover()
				if (r == nil) != c.ok || r != nil && !strings.Contains(fmt.Sprint(r), "V31") {
					t.Errorf("panic %v; want one about V31: %v", r, !c.ok)
				}
			}()
			if _, err := printer.NewARM64Asm(printer.NewDefaultConfig()).Print(f); err != nil {
				t.Error(err)
			}
		})
	}
}

// keepOverPOPCNTQ keeps n virtual vector registers, and phys if it is set, in
// use over a POPCNTQ.
func keepOverPOPCNTQ(ctx *build.Context, n int, phys reg.Register) {
	var vs []reg.Register
	for range n {
		vs = append(vs, ctx.XMM())
	}
	if phys != nil {
		vs = append(vs, phys)
	}
	for _, v := range vs {
		ctx.ARM64("FMOVQ (%0), %F1", []operand.Op{reg.RDI}, []operand.Op{v})
	}
	ctx.POPCNTQ(reg.RAX, reg.RAX)
	for _, v := range vs {
		ctx.ARM64("FMOVQ %F0, (%1)", []operand.Op{v, reg.RDI}, nil)
	}
}
