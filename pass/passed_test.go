package pass_test

import (
	"slices"
	"testing"

	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/reg"
)

// TestPassedRegisters checks that a virtual register does not replace a physical
// one that holds an argument or result of another function.
func TestPassedRegisters(t *testing.T) {
	call := func(ctx *build.Context) { ctx.CALL(operand.LabelRef("g<>(SB)")) }
	set := func(ctx *build.Context) { ctx.MOVQ(operand.U32(1), reg.RAX) }
	cases := []struct {
		Name   string
		Local  bool
		Build  func(ctx *build.Context, use func())
		Shared bool // whether the virtual register in use can be AX
	}{
		{"Argument", false, func(ctx *build.Context, use func()) {
			set(ctx)
			use()
			call(ctx)
			ctx.RET()
		}, false},
		{"ArgumentOnOnePath", false, func(ctx *build.Context, use func()) {
			set(ctx)
			use()
			ctx.JNE(operand.LabelRef("end"))
			call(ctx)
			ctx.Label("end")
			ctx.RET()
		}, false},
		{"SetLater", false, func(ctx *build.Context, use func()) {
			set(ctx)
			use()
			set(ctx)
			call(ctx)
			ctx.RET()
		}, true},
		{"ResultToArgument", false, func(ctx *build.Context, use func()) {
			set(ctx)
			call(ctx)
			use()
			call(ctx)
			ctx.RET()
		}, false},
		{"AfterCalls", false, func(ctx *build.Context, use func()) {
			set(ctx)
			call(ctx)
			use()
			ctx.RET()
		}, true},
		{"Result", true, func(ctx *build.Context, use func()) {
			set(ctx)
			use()
			ctx.RET()
		}, false},
		{"ResultUnchanged", true, func(ctx *build.Context, use func()) {
			ctx.TESTQ(reg.RAX, reg.RAX) // an argument
			use()
			ctx.RET()
		}, false},
		{"NotLocal", false, func(ctx *build.Context, use func()) {
			set(ctx)
			use()
			ctx.RET()
		}, true},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			ctx := build.NewContext()
			if c.Local {
				ctx.Function("f<>")
			} else {
				ctx.Function("f")
			}
			v := ctx.GP64()
			c.Build(ctx, func() {
				ctx.MOVQ(operand.Mem{Base: reg.RDI}, v)
				ctx.MOVQ(v, operand.Mem{Base: reg.RDI, Disp: 8})
			})
			f, err := ctx.Result()
			if err != nil {
				t.Fatal(err)
			}
			if err := pass.Compile.Execute(f); err != nil {
				t.Fatal(err)
			}
			shared := slices.ContainsFunc(f.Functions()[0].Instructions(), func(i *ir.Instruction) bool {
				if i.Opcode != "MOVQ" {
					return false
				}
				_, load := i.Operands[0].(operand.Mem)
				return load && i.Operands[1] == reg.RAX
			})
			if shared != c.Shared {
				t.Errorf("AX is shared: %v; expect %v", shared, c.Shared)
			}
		})
	}
}
