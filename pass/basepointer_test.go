package pass_test

import (
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/reg"
)

func TestVerifyBasePointer(t *testing.T) {
	call := func(ctx *build.Context, name string) { ctx.CALL(operand.LabelRef(name + "(SB)")) }
	slot := operand.NewStackAddr(0)
	cases := []struct {
		Name   string
		Build  func(*build.Context) // the body of a function f
		Reject bool
	}{
		{"Untouched", func(ctx *build.Context) { call(ctx, "·other") }, false},
		{"Read", func(ctx *build.Context) {
			ctx.MOVQ(reg.RBP, slot)
			call(ctx, "·other")
		}, false},
		{"Written", func(ctx *build.Context) {
			ctx.MOVQ(reg.RAX, reg.RBP)
			ctx.INCQ(reg.RCX)
			call(ctx, "·other")
		}, true},
		{"WrittenInPart", func(ctx *build.Context) {
			ctx.MOVB(reg.AL, reg.BPB)
			call(ctx, "·other")
		}, true},
		{"WrittenAfter", func(ctx *build.Context) {
			call(ctx, "·other")
			ctx.MOVQ(reg.RAX, reg.RBP)
		}, false},
		{"WrittenAfterInLoop", func(ctx *build.Context) {
			ctx.Label("loop")
			call(ctx, "·other")
			ctx.MOVQ(reg.RAX, reg.RBP)
			ctx.DECQ(reg.RCX)
			ctx.JNE(operand.LabelRef("loop"))
		}, true},
		{"Restored", func(ctx *build.Context) {
			ctx.MOVQ(reg.RBP, slot)
			ctx.MOVQ(reg.RAX, reg.RBP)
			ctx.MOVQ(slot, reg.RBP)
			call(ctx, "·other")
		}, false},
		{"RestoredOnOnePath", func(ctx *build.Context) {
			ctx.MOVQ(reg.RBP, slot)
			ctx.XORQ(reg.RBP, reg.RBP)
			ctx.JNE(operand.LabelRef("call"))
			ctx.MOVQ(slot, reg.RBP)
			ctx.Label("call")
			call(ctx, "·other")
		}, true},
		{"LoadedFromElsewhere", func(ctx *build.Context) {
			ctx.MOVQ(operand.Mem{Base: reg.RAX}, reg.RBP)
			call(ctx, "·other")
		}, true},
		{"HalfRestored", func(ctx *build.Context) {
			ctx.MOVL(slot, reg.EBP)
			call(ctx, "·other")
		}, true},
		{"InFile", func(ctx *build.Context) {
			ctx.XORQ(reg.RBP, reg.RBP)
			call(ctx, "·leaf")
			call(ctx, "leaf")
			call(ctx, "·callsLeaf")
			call(ctx, "local<>")
			call(ctx, "·f")
		}, false},
		{"InFileCallsOther", func(ctx *build.Context) {
			ctx.XORQ(reg.RBP, reg.RBP)
			call(ctx, "·callsCallsOther")
		}, true},
		{"SameNameElsewhere", func(ctx *build.Context) {
			ctx.XORQ(reg.RBP, reg.RBP)
			call(ctx, "runtime·leaf")
		}, true},
		{"Offset", func(ctx *build.Context) {
			ctx.XORQ(reg.RBP, reg.RBP)
			ctx.CALL(operand.LabelRef("·leaf+8(SB)"))
		}, true},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("f")
			c.Build(ctx)
			ctx.RET()
			for _, g := range []struct{ name, target string }{
				{"leaf", ""},
				{"local<>", ""},
				{"callsLeaf", "·leaf"},
				// before what it calls, so that it takes more than one look at each
				{"callsCallsOther", "·callsOther"},
				{"callsOther", "·other"},
			} {
				ctx.Function(g.name)
				if g.target != "" {
					call(ctx, g.target)
				}
				ctx.RET()
			}
			f, err := ctx.Result()
			if err != nil {
				t.Fatal(err)
			}
			p := pass.Concat(pass.FunctionPass(pass.LabelTarget), pass.FunctionPass(pass.CFG))
			if err := p.Execute(f); err != nil {
				t.Fatal(err)
			}
			err = pass.VerifyBasePointer(f)
			if (err != nil) != c.Reject {
				t.Errorf("got error %v; expect one: %v", err, c.Reject)
			}
			if err != nil && !strings.HasPrefix(err.Error(), "function f: CALL ") {
				t.Errorf("error does not name the call: %v", err)
			}
		})
	}
}

// TestAllocateRegistersBasePointerCall checks that virtual registers do not get
// the base pointer in a function that calls others, however many there are.
func TestAllocateRegistersBasePointerCall(t *testing.T) {
	cases := []struct {
		Name      string
		Registers int
		Call      bool
		Error     string
	}{
		{"AllWithoutCall", 15, false, ""},
		{"OthersWithCall", 14, true, ""},
		{"AllWithCall", 15, true, "function f: failed to allocate registers (BP is not available, as the function uses CALL)"},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("f")
			x := make([]reg.GPVirtual, c.Registers)
			for i := range x {
				x[i] = ctx.GP64()
				ctx.MOVQ(operand.U64(i), x[i])
			}
			for i := range x {
				ctx.ADDQ(x[i], x[0])
			}
			if c.Call {
				ctx.CALL(operand.LabelRef("·other(SB)"))
			}
			ctx.RET()
			f, err := ctx.Result()
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if err := pass.Compile.Execute(f); err != nil {
				got = err.Error()
			}
			if got != c.Error {
				t.Errorf("got error %q; expect %q", got, c.Error)
			}
		})
	}
}
