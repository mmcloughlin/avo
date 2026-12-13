package pass_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/reg"
)

// TestVectorRegisters16To31 checks that a function only gets the vector
// registers that need AVX-512 if it needs AVX-512 anyway, and that it says so.
func TestVectorRegisters16To31(t *testing.T) {
	cases := []struct {
		Name  string
		Live  int // registers in use at the same time
		Other func(ctx *build.Context)
		ISA   []string // nil for an error
	}{
		{"All16", 16, nil, []string{"AVX", "AVX2"}},
		{"TooMany", 17, nil, nil},
		{"WithAVX512", 17, func(ctx *build.Context) { ctx.VPXORD(reg.Z0, reg.Z0, reg.Z0) }, []string{"AVX", "AVX2", "AVX512F", "AVX512VL"}},
		{"WithAVX512NotNeeded", 15, func(ctx *build.Context) { ctx.VPXORD(reg.Z0, reg.Z0, reg.Z0) }, []string{"AVX", "AVX2", "AVX512F"}},
		{"ChosenByAuthor", 0, func(ctx *build.Context) { ctx.VPADDD(reg.Y1, reg.Y2, reg.Y16) }, []string{"AVX", "AVX2", "AVX512F", "AVX512VL"}},
		{"ChosenByAuthorAndMore", 17, func(ctx *build.Context) { ctx.VPADDD(reg.Y1, reg.Y2, reg.Y16) }, []string{"AVX", "AVX2", "AVX512F", "AVX512VL"}},
		{"IndexRegister", 0, func(ctx *build.Context) {
			ctx.VPGATHERDD(operand.Mem{Base: reg.RAX, Index: reg.Y20, Scale: 4}, reg.K1, reg.Y1)
		}, []string{"AVX", "AVX2", "AVX512F", "AVX512VL"}},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			ctx := build.NewContext()
			ctx.Function("f")
			m := operand.Mem{Base: reg.RAX}
			sum := reg.Register(reg.Y0)
			var live []reg.VecVirtual
			for i := range c.Live {
				y := ctx.YMM()
				ctx.VMOVUPS(m.Offset(32*i), y)
				live = append(live, y)
			}
			if c.Other != nil {
				c.Other(ctx)
			}
			if c.Live > 0 {
				sum = live[0]
			}
			for _, y := range live {
				ctx.VPADDD(y, sum, sum)
			}
			ctx.VPADDD(sum, sum, sum)
			ctx.VMOVUPS(sum, m)
			ctx.RET()

			f, err := ctx.Result()
			if err != nil {
				t.Fatal(err)
			}
			err = pass.Compile.Execute(f)
			if c.ISA == nil {
				if err == nil || !strings.Contains(err.Error(), "uses no AVX-512") {
					t.Errorf("error %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := f.Functions()[0].ISA; !slices.Equal(got, c.ISA) {
				t.Errorf("requires %v; expect %v", got, c.ISA)
			}
		})
	}
}
