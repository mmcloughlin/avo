package cancelling

import (
	"encoding/binary"
	"testing"

	"golang.org/x/sys/cpu"
)

//go:generate go run asm.go -out cancelling.s -stubs stub.go

// TestHorizontalSubtract checks that a horizontal subtraction with the same register
// as both sources is taken to read it.
func TestHorizontalSubtract(t *testing.T) {
	cases := []struct {
		name  string
		f     func(dst, x, other *[16]byte)
		words bool
		avx   bool
	}{
		{"PHSUBW", SubW, true, false},
		{"PHSUBSW", SubSW, true, false},
		{"PHSUBD", SubD, false, false},
		{"VPHSUBW", VSubW, true, true},
		{"VPHSUBSW", VSubSW, true, true},
		{"VPHSUBD", VSubD, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !cpu.X86.HasSSSE3 || c.avx && !cpu.X86.HasAVX {
				t.Skip("requires SSSE3 or AVX")
			}
			var x, other, got, want [16]byte
			for i := range other {
				other[i] = byte(0xa0 + i)
			}
			// The elements are 3*i*i, whose differences do not saturate.
			if c.words {
				for i := range 8 {
					binary.LittleEndian.PutUint16(x[2*i:], uint16(3*i*i))
					j := i % 4
					binary.LittleEndian.PutUint16(want[2*i:], uint16(3*(2*j)*(2*j)-3*(2*j+1)*(2*j+1)))
				}
			} else {
				for i := range 4 {
					binary.LittleEndian.PutUint32(x[4*i:], uint32(3*i*i))
					j := i % 2
					binary.LittleEndian.PutUint32(want[4*i:], uint32(3*(2*j)*(2*j)-3*(2*j+1)*(2*j+1)))
				}
			}
			for i := range want {
				want[i] ^= other[i]
			}
			if c.f(&got, &x, &other); got != want {
				t.Errorf("got  %x\nwant %x", got, want)
			}
		})
	}
}
