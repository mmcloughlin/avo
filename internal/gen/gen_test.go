package gen

import "testing"

func TestBuilderInterfaces(t *testing.T) {
	_ = []Builder{
		NewAsmTest,
		NewGoData,
		NewGoDataTest,
		NewCtors,
		NewCtorsTest,
		NewBuild,
		NewMOV,
	}
}

// TestAsmTestImm64Arg exercises the largest immediate argument. The package
// previously failed to compile on 32-bit platforms, see issue #154.
func TestAsmTestImm64Arg(t *testing.T) {
	got := asmtest{}.arg("imm64", 0)
	if expect := "$9223372036854775807"; got != expect {
		t.Fatalf("arg(\"imm64\") = %q; expect %q", got, expect)
	}
}
