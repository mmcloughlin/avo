package pass_test

import (
	"testing"

	"github.com/mmcloughlin/avo/attr"
	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/reg"
)

func TestZeroExtend32BitOutputs(t *testing.T) {
	collection := reg.NewCollection()
	v16 := collection.GP16()
	v32 := collection.GP32()

	i := &ir.Instruction{
		Outputs: []operand.Op{
			reg.R8B,
			reg.R9W,
			reg.R10L,
			reg.R11,
			v16,
			v32,
		},
	}

	err := pass.ZeroExtend32BitOutputs(i)
	if err != nil {
		t.Fatal(err)
	}

	got := i.Outputs
	expect := []reg.Register{
		reg.R8B,
		reg.R9W,
		reg.R10, // converted from R10L
		reg.R11,
		v16,
		v32.As64(), // converted from 32-bit
	}

	if len(expect) != len(got) {
		t.Fatal("length mismatch")
	}

	for j := range got {
		r, ok := got[j].(reg.Register)
		if !ok {
			t.Fatalf("expected register; got %s", got[j].Asm())
		}

		if !reg.Equal(expect[j], r) {
			t.Fatalf("got %s; expect %s", expect[j].Asm(), r.Asm())
		}
	}
}

func TestLivenessBasic(t *testing.T) {
	// Build: a = 1, b = 2, a = a+b
	ctx := build.NewContext()
	ctx.Function("add")
	a := ctx.GP64()
	b := ctx.GP64()
	ctx.MOVQ(operand.U64(1), a)
	ctx.MOVQ(operand.U64(2), b)
	ctx.ADDQ(a, b)

	AssertLiveness(t, ctx,
		[][]reg.Register{
			{},
			{a},
			{a, b},
		},
		[][]reg.Register{
			{a},
			{a, b},
			{},
		},
	)
}

func AssertLiveness(t *testing.T, ctx *build.Context, in, out [][]reg.Register) {
	t.Helper()
	fn := ConstructLiveness(t, ctx)
	is := fn.Instructions()

	if len(in) != len(is) || len(out) != len(is) {
		t.Fatalf("%d instructions: %d/%d in/out expectations", len(is), len(in), len(out))
	}

	for idx, i := range is {
		AssertRegistersMatchSet(t, in[idx], i.LiveIn)
		AssertRegistersMatchSet(t, out[idx], i.LiveOut)
	}
}

func AssertRegistersMatchSet(t *testing.T, rs []reg.Register, s reg.MaskSet) {
	t.Helper()
	if !s.Equals(reg.NewMaskSetFromRegisters(rs)) {
		t.Fatalf("register slice does not match set: %#v and %#v", rs, s)
	}
}

func ConstructLiveness(t *testing.T, ctx *build.Context) *ir.Function {
	t.Helper()
	return BuildFunction(t, ctx, pass.LabelTarget, pass.CFG, pass.Liveness)
}

func TestAllocateRegistersBasePointerDeprioritized(t *testing.T) {
	// Construct a function that requires n general-purpose registers all live
	// at once. Choose n to be the maximal possible number of registers without
	// touching the base pointer.
	n := 14

	ctx := build.NewContext()
	ctx.Function("sum")
	ctx.SignatureExpr("func() uint64")

	x := make([]reg.GPVirtual, n)
	for i := range n {
		x[i] = ctx.GP64()
		ctx.MOVQ(operand.U64(i), x[i])
	}

	for i := 1; i < n; i++ {
		ctx.ADDQ(x[i], x[0])
	}

	ctx.Store(x[0], ctx.ReturnIndex(0))
	ctx.RET()

	// Build and compile the function up to register allocation.
	fn := BuildFunction(t, ctx, pass.LabelTarget, pass.CFG, pass.Liveness, pass.AllocateRegisters, pass.BindRegisters)

	// Verify this function uses n registers, but not the base pointer.
	ps := map[reg.Physical]bool{}
	for _, i := range fn.Instructions() {
		for _, r := range i.OutputRegisters() {
			ps[reg.ToPhysical(r)] = true
		}
	}

	if len(ps) != n {
		t.Fatalf("expected function to require %d registers", n)
	}

	for p := range ps {
		if (p.Info() & reg.BasePointer) != 0 {
			t.Fatal("base pointer used")
		}
	}
}

func TestEnsureBasePointerCalleeSavedFrameless(t *testing.T) {
	// Construct a function that writes to the base pointer.
	ctx := build.NewContext()
	ctx.Function("clobber")
	ctx.ADDQ(reg.RAX, reg.RBP)

	// Build the function with the EnsureBasePointerCalleeSaved pass.
	fn := BuildFunction(t, ctx, pass.EnsureBasePointerCalleeSaved)

	// Since the function was frameless, expect that the pass would have
	expect := 8
	if fn.LocalSize != expect {
		t.Fatalf("expected frame size %d; got %d", expect, fn.LocalSize)
	}
}

func TestEnsureBasePointerCalleeSavedWithFrame(t *testing.T) {
	// Construct a function that writes to the base pointer, but already has a
	// stack frame.
	expect := 64

	ctx := build.NewContext()
	ctx.Function("clobber")
	ctx.AllocLocal(expect)
	ctx.ADDQ(reg.RAX, reg.RBP)

	// Build the function with the EnsureBasePointerCalleeSaved pass.
	fn := BuildFunction(t, ctx, pass.EnsureBasePointerCalleeSaved)

	// Expect that since the function already has a stack frame, there's no need to increase its size.
	if fn.LocalSize != expect {
		t.Fatalf("expected frame size %d; got %d", expect, fn.LocalSize)
	}
}

func TestEnsureBasePointerCalleeSavedNOFRAME(t *testing.T) {
	// Construct a NOFRAME function that writes to base pointer.
	ctx := build.NewContext()
	ctx.Function("clobber")
	ctx.Attributes(attr.NOFRAME)
	ctx.ADDQ(reg.RAX, reg.RBP)

	// Build the function.
	fn := BuildFunction(t, ctx)

	// Expect the pass to fail due to NOFRAME exception.
	if err := pass.EnsureBasePointerCalleeSaved(fn); err == nil {
		t.Fatal("expected error from NOFRAME function that clobbers base pointer")
	}
}

// TestAllocateRegistersNativeOperands checks that operands of native
// instructions which liveness alone would let share a register do not.
func TestAllocateRegistersNativeOperands(t *testing.T) {
	type ops = []operand.Op
	cases := []struct {
		name string
		// add adds the instruction, with inputs p and q of which neither is
		// used again, and returns the output that is.
		add func(ctx *build.Context, p, q reg.Register) reg.Register
		// both is how many operands are both read and written.
		both int
	}{
		{"InputReadAfterOutput", func(ctx *build.Context, p, q reg.Register) reg.Register {
			s := ctx.GP64()
			ctx.ARM64("MOVD (%0), %2; ADD %1, %2, %2", ops{p, q}, ops{s})
			return s
		}, 0},
		{"Temporaries", func(ctx *build.Context, p, q reg.Register) reg.Register {
			a, b, s := ctx.GP64(), ctx.GP64(), ctx.GP64()
			ctx.AMD64("MOVQ (%0), %2; MOVQ (%1), %3; LEAQ (%2)(%3*1), %4", ops{p, q}, ops{a, b, s})
			return s
		}, 0},
		{"StoreExclusive", func(ctx *build.Context, p, q reg.Register) reg.Register {
			s := ctx.GP64()
			ctx.ARM64("STLXR %0, (%1), %2", ops{q, p}, ops{s})
			return s
		}, 0},
		{"UnusedResults", func(ctx *build.Context, p, _ reg.Register) reg.Register {
			a, b, s := ctx.GP64(), ctx.GP64(), ctx.GP64()
			ctx.ARM64("LDP.P 16(%0), (%2, %3)", ops{p}, ops{p, a, b})
			ctx.MOVQ(operand.U32(1), s)
			return s
		}, 1},
		{"FixedRegister", func(ctx *build.Context, p, _ reg.Register) reg.Register {
			s := ctx.GP64()
			ctx.MOVQ(p, reg.RAX)
			ctx.AMD64("MOVQ $1, %1; ADDQ (%0), %1", ops{reg.RAX}, ops{s})
			return s
		}, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("f")
			ctx.SignatureExpr("func(p, q *uint64) uint64")
			q := ctx.Load(ctx.Param("q"), ctx.GP64())
			p := ctx.Load(ctx.Param("p"), ctx.GP64())
			ctx.Store(c.add(ctx, p, q), ctx.ReturnIndex(0))
			ctx.RET()

			fn := BuildFunction(t, ctx, pass.LabelTarget, pass.CFG, pass.Liveness, pass.AllocateRegisters, pass.BindRegisters)
			for _, i := range fn.Instructions() {
				if i.Native == nil {
					continue
				}
				rs, shared := i.Registers(), 0
				for x, r := range rs {
					for _, s := range rs[x+1:] {
						if r.Asm() == s.Asm() {
							shared++
						}
					}
				}
				if shared != c.both {
					t.Errorf("%s has %d pairs of operands in one register; want %d", i.Native.Text, shared, c.both)
				}
			}
		})
	}
}
