package issue436

import "testing"

//go:generate go run asm.go -out issue436.s -stubs stub.go

func TestMoves(t *testing.T) {
	const x = 0x1111111122222222
	p := [4]uint32{1, 2, 3, 4}
	var out [3][2]uint64
	Moves(x, &p, &out)
	if want := [4]uint32{1, 2, 0x22222222, 4}; p != want {
		t.Errorf("memory %#x; expect %#x", p, want)
	}
	if want := [3][2]uint64{{1, 0}, {0x22222222, 0}, {0x22222222, 0}}; out != want {
		t.Errorf("registers %#x; expect %#x", out, want)
	}
}

func TestPair(t *testing.T) {
	if a, b := Pair(1, 2); a != 1 || b != 2 {
		t.Errorf("Pair(1, 2) = %d, %d", a, b)
	}
}
