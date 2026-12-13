package arm64lower

import (
	"bytes"
	"testing"
)

func TestCallMove(t *testing.T) {
	for _, n := range []int{0, 1, 33, 5000} {
		for _, reps := range []int{1, 3} {
			src := make([]byte, n+1)
			for i := range src {
				src[i] = byte(i*7 + 1)
			}
			want := append(bytes.Repeat(src[:n], reps), 0)
			wantX := uint64(5)
			for range reps {
				wantX = wantX*31 + 1
			}
			got := make([]byte, n*reps+1)
			if x := CallMove(&got[0], &src[0], n, reps, 5); x != wantX {
				t.Errorf("n=%d reps=%d: returned %d, want %d", n, reps, x, wantX)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("n=%d reps=%d: wrong copy", n, reps)
			}
		}
	}
}

func TestCallSub(t *testing.T) {
	for _, c := range [][2]uint64{{0, 0}, {10, 3}, {3, 10}, {1 << 63, 1}} {
		if got, want := CallSub(c[0], c[1]), (c[0]-c[1])^c[0]; got != want {
			t.Errorf("CallSub(%d, %d) = %d, want %d", c[0], c[1], got, want)
		}
	}
}

func TestCallChain(t *testing.T) {
	for _, n := range []int{1, 2, 7} {
		const x, y = 0x123456789, 0xfedcba987654321
		want := uint64(x)
		for range n {
			for i := uint64(5); i > 0; i-- {
				want = (want + y) ^ i
			}
			want -= y
		}
		if got := CallChain(x, y, n); got != want {
			t.Errorf("n=%d: got %#x, want %#x", n, got, want)
		}
	}
}

func TestCallRegisters(t *testing.T) {
	for _, c := range [][3]uint64{{0, 0, 0}, {1, 2, 3}, {0x123456789, 17, 0xfedcba987654321}, {1 << 63, 67, 5}} {
		x, y, z := c[0], c[1], c[2]
		want := ((x*31+y)*31 + y*z) + (x + 9) + (y+y*z)<<(y&63)
		if got := CallRegisters(x, y, z); got != want {
			t.Errorf("CallRegisters(%d, %d, %d) = %#x, want %#x", x, y, z, got, want)
		}
	}
}
