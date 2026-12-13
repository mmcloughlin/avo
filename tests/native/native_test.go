//go:build amd64 || arm64

package native

import (
	"bytes"
	"encoding/binary"
	"slices"
	"testing"
)

//go:generate go run asm.go -arch amd64 -out native.s -stubs stub.go
//go:generate go run asm.go -arch arm64 -out native.s

func TestFill(t *testing.T) {
	const v = 0x0123456789abcdef
	for _, n := range []int{32, 64, 160} {
		got := make([]byte, n+8) // the last 8 must stay zero
		Fill(got[:n], v)
		want := bytes.Repeat(binary.LittleEndian.AppendUint64(nil, v), n/8)
		if want = append(want, make([]byte, 8)...); !bytes.Equal(got, want) {
			t.Errorf("n=%d: got %x, want %x", n, got, want)
		}
	}
}

func TestCopy32(t *testing.T) {
	for _, n := range []int{1, 2, 5} {
		src := make([]byte, 32*n)
		for i := range src {
			src[i] = byte(i + 1)
		}
		var want uint64
		for i := 0; i < len(src); i += 32 {
			want += binary.LittleEndian.Uint64(src[i:])
		}
		got := make([]byte, len(src)+8)
		if sum := Copy32(&got[0], &src[0], n); sum != want {
			t.Errorf("n=%d: sum %x, want %x", n, sum, want)
		}
		if !bytes.Equal(got, slices.Concat(src, make([]byte, 8))) {
			t.Errorf("n=%d: got %x, want %x", n, got, src)
		}
	}
}

func TestWeigh(t *testing.T) {
	if got := Weigh(&[2]uint64{1000, 23}, 7); got != 1161 {
		t.Errorf("got %d, want 1161", got)
	}
}
