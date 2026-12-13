package printer_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/attr"
	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/printer"
	"github.com/mmcloughlin/avo/reg"
)

func printCompiledARM64(t *testing.T, ctx *build.Context, cfg printer.Config) (string, error) {
	t.Helper()
	f, err := ctx.Result()
	if err != nil {
		t.Fatal(err)
	}
	if err := pass.Compile.Execute(f); err != nil {
		t.Fatal(err)
	}
	out, err := printer.NewARM64Asm(cfg).Print(f)
	return string(out), err
}

func TestARM64Call(t *testing.T) {
	const memmove = operand.LabelRef("runtime·memmove(SB)")
	t.Run("ArgumentsAndSlots", func(t *testing.T) {
		out, err := printCompiledARM64(t, foldContext(func(ctx *build.Context) {
			args, saved := ctx.AllocLocal(24), ctx.AllocLocal(8)
			a := ctx.GP64()
			ctx.MOVQ(operand.U32(1), a)
			ctx.MOVQ(a, args)
			ctx.MOVQ(a, saved)
			ctx.CALL(memmove)
			ctx.MOVQ(saved, a)
		}), printer.Config{ARM64PromoteStackSlots: true})
		if err != nil {
			t.Fatal(err)
		}
		// Promoting either would add as many moves as it removes.
		expectLines(t, out, []string{
			"MOVD R0, 8(RSP)", "MOVD R0, 32(RSP)", "CALL runtime·memmove(SB)", "MOVD 32(RSP), R0",
		}, []string{"R19"})
	})
	t.Run("PromotedOverCall", func(t *testing.T) {
		out, err := printCompiledARM64(t, foldContext(func(ctx *build.Context) {
			arg, n := ctx.AllocLocal(8), ctx.AllocLocal(8)
			ctx.MOVQ(operand.U32(1), arg)
			ctx.MOVQ(operand.U32(9), n)
			ctx.Label("loop")
			ctx.ADDQ(operand.U32(3), arg)
			ctx.DECQ(n)
			ctx.JNE(operand.LabelRef("loop"))
			ctx.CALL(memmove) // reads arg; n is not needed again
			ctx.ADDQ(operand.U32(5), arg)
			ctx.CALL(memmove)
		}), printer.Config{ARM64PromoteStackSlots: true})
		if err != nil {
			t.Fatal(err)
		}
		expectLines(t, out, []string{
			"ADD $0x00000003, R20, R20",
			"MOVD R20, 8(RSP)\n MOVD R19, 16(RSP)\n CALL runtime·memmove(SB)\n MOVD 8(RSP), R20\n ADD $0x00000005, R20, R20\n MOVD R20, 8(RSP)\n CALL runtime·memmove(SB)\n RET",
		}, nil)
	})
	t.Run("RenamedCallee", func(t *testing.T) {
		ctx := build.NewContext()
		for _, name := range []string{"callee_amd64", "caller"} {
			ctx.Function(name)
			ctx.SignatureExpr("func()")
			if name == "caller" {
				ctx.CALL(operand.LabelRef("·callee_amd64(SB)"))
				ctx.CALL(operand.LabelRef("·callee_amd64<ABI0>(SB)"))
				ctx.CALL(operand.LabelRef("·callee_amd64+0(SB)"))
				ctx.CALL(operand.LabelRef("·elsewhere_amd64(SB)"))
			}
			ctx.RET()
		}
		out, err := printCompiledARM64(t, ctx, printer.Config{})
		if err != nil {
			t.Fatal(err)
		}
		expectLines(t, out, []string{
			"TEXT ·callee_arm64(SB)", "CALL ·callee_arm64(SB)", "CALL ·callee_arm64<ABI0>(SB)", "CALL ·callee_arm64+0(SB)", "CALL ·elsewhere_amd64(SB)",
		}, nil)
	})

	for _, c := range []struct {
		name string
		body func(*build.Context)
		err  string
	}{
		{"LiveGP", func(ctx *build.Context) {
			ctx.MOVQ(operand.U32(1), reg.RBX)
			ctx.CALL(memmove)
			ctx.INCQ(reg.RBX)
		}, "BX would be overwritten"},
		{"LiveVirtualVector", func(ctx *build.Context) {
			x := ctx.XMM()
			ctx.PXOR(x, x)
			ctx.CALL(memmove)
			ctx.MOVOU(x, operand.Mem{Base: ctx.Load(ctx.Param("p"), ctx.GP64())})
		}, "X0 would be overwritten"},
		{"LiveAroundLoop", func(ctx *build.Context) {
			n := ctx.GP64()
			ctx.MOVQ(operand.U32(3), n)
			ctx.Label("loop")
			ctx.DECQ(n)
			ctx.JEQ(operand.LabelRef("done"))
			ctx.CALL(memmove)
			ctx.JMP(operand.LabelRef("loop"))
			ctx.Label("done")
		}, "would be overwritten"},
		{"RegisterResult", func(ctx *build.Context) {
			ctx.CALL(operand.LabelRef("·f(SB)"))
			ctx.INCQ(reg.RAX)
		}, "AX would be overwritten"},
		{"LocalLabel", func(ctx *build.Context) {
			ctx.CALL(operand.LabelRef("somewhere"))
		}, "must be a function symbol"},
		{"Offset", func(ctx *build.Context) {
			ctx.CALL(operand.LabelRef("runtime·memmove+8(SB)"))
		}, "must be the start of a function"},
		{"OffsetInFile", func(ctx *build.Context) {
			ctx.CALL(operand.LabelRef("·f<ABI0>-8(SB)"))
		}, "must be the start of a function"},
		{"ABIInternal", func(ctx *build.Context) {
			ctx.CALL(operand.LabelRef("runtime·memmove<ABIInternal>(SB)"))
		}, "ABIInternal"},
		{"NoFrame", func(ctx *build.Context) {
			ctx.Attributes(attr.NOFRAME)
			ctx.CALL(memmove)
		}, "link register"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("f")
			ctx.SignatureExpr("func(p *byte)")
			c.body(ctx)
			ctx.RET()
			_, err := printCompiledARM64(t, ctx, printer.Config{})
			if err == nil || !strings.Contains(err.Error(), c.err) {
				t.Fatalf("error %v; want one containing %q", err, c.err)
			}
		})
	}
	t.Run("FlagsAcross", func(t *testing.T) {
		defer func() {
			if recover() == nil {
				t.Error("a branch read flags from before a call")
			}
		}()
		_, _ = printCompiledARM64(t, foldContext(func(ctx *build.Context) {
			ctx.CMPQ(reg.RAX, reg.RBX)
			ctx.CALL(memmove)
			ctx.JEQ(operand.LabelRef("end"))
			ctx.Label("end")
		}), printer.Config{})
	})
}

// TestARM64CallTwins checks calls to a generic function and its BMI2 twin, of
// which only one is emitted: calls to either go to that one.
func TestARM64CallTwins(t *testing.T) {
	for _, c := range []struct {
		name       string
		generic    string
		call       string
		preferBMI2 bool
		want       string // the call emitted
	}{
		{"SkippedBMI2", "h_amd64", "h_bmi2", false, "CALL ·h_arm64(SB)"},
		{"SkippedBMI2NoSuffix", "h", "h_bmi2", false, "CALL ·h(SB)"},
		{"EmittedNoSuffix", "h", "h", false, "CALL ·h(SB)"},
		{"SkippedGeneric", "h", "h", true, "CALL ·h_arm64(SB)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx := build.NewContext()
			for _, name := range []string{c.generic, "h_bmi2"} {
				ctx.Function(name)
				ctx.SignatureExpr("func()")
				ctx.RET()
			}
			ctx.Function("caller")
			ctx.SignatureExpr("func()")
			ctx.CALL(operand.LabelRef("·" + c.call + "(SB)"))
			ctx.RET()
			out, err := printCompiledARM64(t, ctx, printer.Config{ARM64PreferBMI2: c.preferBMI2})
			if err != nil {
				t.Fatal(err)
			}
			expectLines(t, out, []string{c.want}, nil)
		})
	}
}

// TestARM64CallRegisters checks that a register holds at a call what it does on
// amd64, since the callee may take it as an argument: nothing may remove or
// rename a write to it, even if the caller has no use for it, and no such code is
// refused.
func TestARM64CallRegisters(t *testing.T) {
	const callee = operand.LabelRef("·elsewhere(SB)")
	for _, c := range []struct {
		name string
		body func(ctx *build.Context, slot operand.Mem)
		want string
	}{
		{"Coalesce", func(ctx *build.Context, slot operand.Mem) {
			v := ctx.Load(ctx.Param("x"), ctx.GP64())
			ctx.MOVQ(v, slot)
			for range 3 {
				ctx.ADDQ(operand.U32(3), slot)
			}
			ctx.MOVQ(v, reg.RAX) // v is in AX, so this is pruned
			ctx.CALL(callee)
		}, "MOVD x+0(FP), R0\n MOVD R0, R19\n"},
		{"ShiftCount", func(ctx *build.Context, _ operand.Mem) {
			ctx.Load(ctx.Param("x"), reg.RBX)
			ctx.MOVQ(reg.RBX, reg.RCX)
			ctx.SHLQ(reg.CL, reg.RDX)
			ctx.CALL(callee)
			ctx.MOVQ(operand.U32(1), reg.RCX)
		}, "MOVD R3, R1\n"},
		{"MultiplyAdd", func(ctx *build.Context, _ operand.Mem) {
			ctx.Load(ctx.Param("x"), reg.RBX)
			ctx.IMULQ(reg.RBX, reg.RCX)
			ctx.ADDQ(reg.RCX, reg.RDX)
			ctx.CALL(callee)
		}, "MUL R3, R1, R1\n ADD R1, R2, R2\n"},
		{"Vector", func(ctx *build.Context, _ operand.Mem) {
			ctx.PXOR(reg.X3, reg.X3)
			ctx.CALL(callee)
		}, "VEOR V3.B16, V3.B16, V3.B16\n"},
		// SETEQ keeps the zeroed bits, so the last MOVQ reads what XORL wrote.
		{"PartialWriteOnOnePath", func(ctx *build.Context, slot operand.Mem) {
			ctx.Load(ctx.Param("x"), reg.RAX)
			ctx.XORL(reg.ECX, reg.ECX)
			ctx.TESTQ(reg.RAX, reg.RAX)
			ctx.JEQ(operand.LabelRef("skip"))
			ctx.CMPQ(reg.RAX, operand.U8(1))
			ctx.SETEQ(reg.CL)
			ctx.MOVQ(reg.RCX, slot)
			ctx.Label("skip")
			ctx.CALL(callee)
		}, "R1\n"},
	} {
		for _, promote := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/promote=%v", c.name, promote), func(t *testing.T) {
				ctx := build.NewContext()
				ctx.Function("f")
				ctx.SignatureExpr("func(x uint64)")
				c.body(ctx, ctx.AllocLocal(8))
				ctx.RET()
				out, err := printCompiledARM64(t, ctx, printer.Config{ARM64PromoteStackSlots: promote})
				if err != nil {
					t.Fatal(err)
				}
				want := c.want
				if !promote {
					want = strings.Replace(want, "MOVD R0, R19", "MOVD R0, 8(RSP)", 1)
				}
				expectLines(t, out, []string{want}, nil)
			})
		}
	}
}
