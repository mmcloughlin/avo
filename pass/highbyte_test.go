package pass_test

import (
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/reg"
)

func TestHighBytes(t *testing.T) {
	const (
		register = "both the high byte of a register and"
		wide     = "both the high byte of a register and a 64-bit operand"
	)
	cases := []struct {
		name string
		code func(ctx *build.Context)
		err  string // none if empty
	}{
		{"legacy registers", func(ctx *build.Context) { ctx.ADDB(reg.AH, reg.BL) }, ""},
		{"two high bytes", func(ctx *build.Context) { ctx.ADDB(reg.AH, reg.BH) }, ""},
		{"low byte of SI", func(ctx *build.Context) { ctx.ADDB(reg.AH, reg.SIB) }, register + " SI"},
		{"low byte of R8", func(ctx *build.Context) { ctx.ADDB(reg.R8B, reg.AH) }, register + " R8"},
		{"extension to ESI", func(ctx *build.Context) { ctx.MOVBLZX(reg.AH, reg.ESI) }, ""},
		{"extension to R8L", func(ctx *build.Context) { ctx.MOVBLZX(reg.AH, reg.R8L) }, register + " R8"},
		{"extension to 64 bits", func(ctx *build.Context) { ctx.MOVBQZX(reg.AH, reg.RBX) }, wide},
		{"base SI", func(ctx *build.Context) { ctx.MOVB(reg.AH, operand.Mem{Base: reg.RSI}) }, ""},
		{"base R8", func(ctx *build.Context) { ctx.MOVB(reg.AH, operand.Mem{Base: reg.R8}) }, register + " R8"},
		{"index R9", func(ctx *build.Context) {
			ctx.MOVB(operand.Mem{Base: reg.RSI, Index: reg.R9, Scale: 1}, reg.AH)
		}, register + " R9"},
		{"stack", func(ctx *build.Context) { ctx.MOVB(reg.AH, ctx.AllocLocal(8)) }, ""},
		{"low bytes only", func(ctx *build.Context) { ctx.MOVBQZX(reg.SIB, reg.R8) }, ""},
		{"virtual, 64 bits", func(ctx *build.Context) {
			x := ctx.GP64()
			ctx.MOVQ(reg.RCX, x)
			ctx.MOVBQZX(x.As8H(), x)
		}, wide},

		// The other registers are all in use, so R8 would come next.
		{"virtual, under pressure", func(ctx *build.Context) {
			var used []reg.GPVirtual
			for range 8 {
				r := ctx.GP64()
				ctx.MOVQ(operand.Mem{Base: reg.RSI}, r)
				used = append(used, r)
			}
			b, p, low := ctx.GP8H(), ctx.GP64(), ctx.GP8L()
			ctx.MOVQ(operand.Mem{Base: reg.RSI}, p)
			ctx.MOVB(operand.Mem{Base: p}, b)
			ctx.MOVB(b, low)
			ctx.MOVB(low, operand.Mem{Base: p})
			for _, r := range used {
				ctx.MOVQ(r, operand.Mem{Base: reg.RSI})
			}
		}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("f")
			c.code(ctx)
			ctx.RET()
			f, err := ctx.Result()
			if err != nil {
				t.Fatal(err)
			}
			err = pass.Compile.Execute(f)
			switch {
			case c.err == "" && err != nil:
				t.Fatal(err)
			case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
				t.Fatalf("got error %v; expect %q", err, c.err)
			}
		})
	}
}
