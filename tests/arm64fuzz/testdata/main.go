// Command main runs the programs that TestPrograms generates, which it is built
// with. It prints a hash of what each leaves behind, or given the name of one,
// all of it.
package main

import (
	"fmt"
	"math/rand"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

type state = [128]uint64

// program is a function under test.
type program struct {
	name string
	seed int64
	run  func(st *state, a, b uint64)
}

// callee is called by the programs. It mixes its arguments and all registers
// into called, changes some arguments, and overwrites all registers.
//
//go:noescape
func callee(a, b, c, d uint64)

var (
	called    uint64
	registers [16]uint64 // for callee
)

// address is where the state is. It has to be the same on both architectures,
// since programs compute with addresses.
const address = 0x123450000000

func mapState() *state {
	const fixedNoReplace = 0x100000
	a, _, errno := syscall.Syscall6(syscall.SYS_MMAP, address, 1<<16, syscall.PROT_READ|syscall.PROT_WRITE,
		syscall.MAP_PRIVATE|syscall.MAP_ANON|fixedNoReplace, ^uintptr(0), 0)
	if errno != 0 || a != address {
		panic(fmt.Sprintf("mmap: %#x, %v", a, errno))
	}
	return (*state)(unsafe.Add(unsafe.Pointer(nil), a+4096))
}

var interesting = []uint64{
	0, 1, 2, 0x7f, 0x80, 0xff, 0x7fff, 0x8000, 0xffff, 0x7fffffff, 0x80000000, 0xffffffff, 1 << 32,
	1<<63 - 1, 1 << 63, 1<<64 - 1, 0xffffffff80000000,
}

// fill sets st to random numbers, among which there are equal ones and others
// that are likely to make a difference.
func fill(st *state, r *rand.Rand) {
	for i := range st {
		switch r.Intn(4) {
		case 0:
			st[i] = interesting[r.Intn(len(interesting))]
		case 1:
			st[i] = uint64(r.Intn(200) - 100)
		default:
			st[i] = r.Uint64()
		}
	}
	if r.Intn(2) == 0 {
		for range 8 {
			st[r.Intn(16)] = st[r.Intn(16)]
		}
	}
}

func main() {
	only := strings.Join(os.Args[1:], " ")
	st := mapState()
	for _, p := range programs {
		if only != "" && p.name != only {
			continue
		}
		r := rand.New(rand.NewSource(p.seed))
		hash := uint64(14695981039346656037)
		for input := range 50 {
			fill(st, r)
			before := *st
			called = 0
			p.run(st, r.Uint64(), r.Uint64())
			for i, v := range append(st[:], called) {
				hash = (hash ^ v) * 1099511628211
				hash ^= hash >> 29
				if only == "" {
					continue
				}
				if i < len(st) {
					fmt.Printf("input %d, word %d: was %#x, is %#x\n", input, i, before[i], v)
				} else {
					fmt.Printf("input %d, registers and arguments at calls: %#x\n", input, v)
				}
			}
		}
		fmt.Printf("%s %#x\n", p.name, hash)
	}
}
