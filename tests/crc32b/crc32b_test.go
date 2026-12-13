package crc32b

import (
	"hash/crc32"
	"testing"

	"golang.org/x/sys/cpu"
)

//go:generate go run asm.go -out crc32b.s -stubs stub.go

func TestCRC(t *testing.T) {
	if !cpu.X86.HasSSE42 {
		t.Skip("requires SSE4.2")
	}
	var p [14]byte
	for i := range p {
		p[i] = byte(0x11 * (i + 1))
	}
	want := crc32.Checksum(p[:], crc32.MakeTable(crc32.Castagnoli))
	if got := ^CRC(&p); got != want {
		t.Errorf("got %#x; expect %#x", got, want)
	}
}
