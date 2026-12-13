package issue508

import "testing"

//go:generate go run asm.go -out issue508.s -stubs stub.go

func TestLowQuad(t *testing.T) {
	in := [2]uint64{1, 2}
	var got [2]uint64
	LowQuad(&in, &got)
	if expect := [2]uint64{1, 0}; got != expect {
		t.Fatalf("LowQuad(%v) = %v; expect %v", in, got, expect)
	}
}
