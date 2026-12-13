package issue128

import (
	"testing"

	"golang.org/x/sys/cpu"
)

//go:generate go run asm.go -out issue128.s -stubs stub.go

func TestUpper(t *testing.T) {
	if !cpu.X86.HasAVX {
		t.Skip("require AVX")
	}
	var a, want [32]byte
	var b, c [16]byte
	for i := range a {
		a[i] = byte(100 + i)
	}
	for i := range b {
		b[i] = byte(1 + i)
	}
	want = a
	copy(want[:], b[:])
	Upper(&a, &b, &c)
	if a != want {
		t.Errorf("a = %v; expect %v", a, want)
	}
	if c != b {
		t.Errorf("c = %v; expect %v", c, b)
	}
}
