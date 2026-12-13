package highbyte

import "testing"

//go:generate go run asm.go -out highbyte.s -stubs stub.go

func TestHigh(t *testing.T) {
	p := [8]uint64{1 << 8, 2 << 8, 3 << 8, 4 << 8, 5 << 8, 6 << 8, 7 << 8, 8 << 8}
	if got, want := High(0x12345678abcd4321, &p), uint64(36<<8+2*0x43); got != want {
		t.Errorf("got sum %#x; expect %#x", got, want)
	}
	if got, want := p[0], uint64(1<<8+0x64); got != want {
		t.Errorf("stored %#x; expect %#x", got, want)
	}
}
