package upper32

import (
	"testing"
)

//go:generate go run asm.go -out upper32.s -stubs stub.go

func TestUpper32(t *testing.T) {
	const n = 14 * 3
	const expect = n * (n + 1) / 2
	if got := Upper32(); got != expect {
		t.Fatalf("Upper32() = %v; expect %v", got, expect)
	}
}

func TestTruncate(t *testing.T) {
	const x, y = 0xdeadbeef00000001, 1
	if got := Truncate(x, y); got != 2 {
		t.Fatalf("Truncate(%#x, %d) = %#x; expect 2", uint64(x), y, got)
	}
}
