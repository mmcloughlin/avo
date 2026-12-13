package issue510

import (
	"testing"

	"golang.org/x/sys/cpu"
)

//go:generate go run asm.go -out issue510.s -stubs stub.go

func TestVector(t *testing.T) {
	cases := []struct {
		Name   string
		Func   func(dst, src *[16]byte)
		Has    bool
		Dst    [16]byte
		Src    [16]byte
		Expect [16]byte
	}{
		// With no round key, these apply the inverse of SubBytes to each byte,
		// which maps 0x63 to 0. The other steps leave equal bytes alone.
		{"DecryptRound", DecryptRound, cpu.X86.HasAES, fill(0x63), fill(0), fill(0)},
		{"DecryptLastRound", DecryptLastRound, cpu.X86.HasAES, fill(0x63), fill(0x11), fill(0x11)},
		{"SignB", SignB, cpu.X86.HasSSSE3, [16]byte{1, 2, 3}, [16]byte{1, 0xff, 0}, [16]byte{1, 0xfe, 0}},
		{"SignW", SignW, cpu.X86.HasSSSE3, [16]byte{1, 0, 2, 0, 3, 0}, [16]byte{1, 0, 0xff, 0xff}, [16]byte{1, 0, 0xfe, 0xff}},
		{"SignD", SignD, cpu.X86.HasSSSE3, [16]byte{4: 2}, [16]byte{4: 0xff, 0xff, 0xff, 0xff}, [16]byte{4: 0xfe, 0xff, 0xff, 0xff}},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			if !c.Has {
				t.Skip("not supported by this CPU")
			}
			got := c.Dst
			if c.Func(&got, &c.Src); got != c.Expect {
				t.Errorf("got %x; expect %x", got, c.Expect)
			}
		})
	}
}

func fill(b byte) (x [16]byte) {
	for i := range x {
		x[i] = b
	}
	return x
}

func TestCompareAndSwap(t *testing.T) {
	cases := []struct {
		Old     uint64
		Swapped bool
		Expect  uint64
	}{
		{5, true, 9},
		{6, false, 5},
	}
	for _, c := range cases {
		p := uint64(5)
		if swapped := CompareAndSwap(&p, c.Old, 9); swapped != c.Swapped || p != c.Expect {
			t.Errorf("CompareAndSwap(5, %d, 9) = %v and left %d; expect %v and %d", c.Old, swapped, p, c.Swapped, c.Expect)
		}
	}
}
