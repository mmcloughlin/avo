package pass_test

import (
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/attr"
	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/reg"
)

// TestEnsureBasePointerCalleeSavedCall checks that only locals that the pass
// added itself are declared to hold no pointers.
func TestEnsureBasePointerCalleeSavedCall(t *testing.T) {
	cases := []struct {
		Name   string
		Locals int
		Call   bool
		Expect bool
	}{
		{"AddedLocals", 0, true, true},
		{"AddedLocalsNoCall", 0, false, false},
		{"AuthorLocals", 8, true, false},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("clobber")
			if c.Locals > 0 {
				ctx.AllocLocal(c.Locals)
			}
			ctx.XORQ(reg.RBP, reg.RBP)
			if c.Call {
				ctx.CALL(operand.LabelRef("·callee(SB)"))
			}
			fn := BuildFunction(t, ctx, pass.EnsureBasePointerCalleeSaved)
			if fn.NoLocalPointers != c.Expect {
				t.Errorf("NoLocalPointers is %v; expect %v", fn.NoLocalPointers, c.Expect)
			}
		})
	}
}

func TestVerifyLocalPointers(t *testing.T) {
	cases := []struct {
		Name       string
		Locals     int
		Declared   bool
		Target     operand.LabelRef
		Attributes attr.Attribute // of inner
		InnerCalls bool
		Error      bool
	}{
		{"External", 8, false, "·other(SB)", 0, false, true},
		{"OtherPackage", 8, false, "runtime·memmove(SB)", 0, false, true},
		{"SameNameInOtherPackage", 8, false, "other·inner(SB)", attr.NOSPLIT, false, true},
		{"Declared", 8, true, "·other(SB)", 0, false, false},
		{"NoLocals", 0, false, "·other(SB)", 0, false, false},
		{"Leaf", 8, false, "·inner(SB)", attr.NOSPLIT, false, false},
		{"LeafThatMaySplit", 8, false, "·inner(SB)", 0, false, true},
		{"NotLeaf", 8, false, "·inner(SB)", attr.NOSPLIT, true, true},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("outer")
			if c.Locals > 0 {
				ctx.AllocLocal(c.Locals)
			}
			if c.Declared {
				ctx.NoLocalPointers()
			}
			ctx.CALL(c.Target)
			ctx.RET()
			ctx.Function("inner")
			ctx.Attributes(c.Attributes)
			if c.InnerCalls {
				ctx.CALL(operand.LabelRef("·other(SB)"))
			}
			ctx.RET()
			f, err := ctx.Result()
			if err != nil {
				t.Fatal(err)
			}
			err = pass.Compile.Execute(f)
			if (err != nil) != c.Error || err != nil && !strings.Contains(err.Error(), "use NoLocalPointers") {
				t.Errorf("error %v; expect one: %v", err, c.Error)
			}
		})
	}
}
