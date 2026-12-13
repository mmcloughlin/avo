// Command cpu checks which registers instructions read and write. It is built
// by TestActionsOnCPU together with a function per instruction form.
package main

import (
	"fmt"
	"maps"
	"math/rand"
	"os"
	"slices"
	"unsafe"
)

// state is the contents of the registers: AX, CX, DX, BX, SI, DI, R8 to R15,
// and Y0 to Y15. The offsets are known to the generated assembly.
type state struct {
	gp [14]uint64
	_  [2]uint64
	y  [16][4]uint64
}

// form is an instruction form. The bits it is said to read and write are set in
// in and out.
type form struct {
	name    string
	run     func(in, out *state)
	mem     bool // has a memory operand, at (R13)
	in, out state
}

const r13 = 11

func randomize(s *state) {
	for i := range s.gp {
		s.gp[i] = rand.Uint64()
	}
	for i := range s.y {
		for j := range s.y[i] {
			s.y[i][j] = rand.Uint64()
		}
	}
}

// each calls f with every word of the states, and its name.
func each(f func(name string, w ...uint64), ss ...*state) {
	w := make([]uint64, len(ss))
	for i := range ss[0].gp {
		for k, s := range ss {
			w[k] = s.gp[i]
		}
		f([]string{"AX", "CX", "DX", "BX", "SI", "DI", "R8", "R9", "R10", "R11", "R12", "R13", "R14", "R15"}[i], w...)
	}
	for i := range ss[0].y {
		for j := range ss[0].y[i] {
			for k, s := range ss {
				w[k] = s.y[i][j]
			}
			f(fmt.Sprintf("Y%d[%d]", i, j), w...)
		}
	}
}

// check runs f twice, from states that differ in all that it is not said to
// read. The results must be the same, and the rest of the state unchanged.
func check(f *form, mem *[16]uint64) map[string]bool {
	errs := map[string]bool{}
	for trial := range 50 {
		var a, b, aout, bout state
		randomize(&a)
		randomize(&b)
		if f.mem {
			a.gp[r13] = uint64(uintptr(unsafe.Pointer(mem)))
		}
		for i, m := range f.in.gp {
			b.gp[i] = a.gp[i]&m | b.gp[i]&^m
		}
		for i := range f.in.y {
			for j, m := range f.in.y[i] {
				b.y[i][j] = a.y[i][j]&m | b.y[i][j]&^m
			}
		}

		var before [16]uint64
		for i := range before {
			before[i] = rand.Uint64()
		}
		if trial%2 == 0 {
			before[0] = a.gp[0] // so that CMPXCHG exchanges
		}
		*mem = before
		f.run(&a, &aout)
		after := *mem
		*mem = before
		f.run(&b, &bout)
		if *mem != after {
			errs["memory depends on a register that is not an input"] = true
		}
		each(func(name string, w ...uint64) {
			start, x, y, out := w[0], w[1], w[2], w[3]
			if (x^y)&out != 0 {
				errs[name+" depends on a register that is not an input"] = true
			}
			if (x^start)&^out != 0 {
				errs[name+" is not an output but changes"] = true
			}
		}, &a, &aout, &bout, &f.out)
	}
	return errs
}

func main() {
	buf := make([]uint64, 32)
	for uintptr(unsafe.Pointer(&buf[0]))%64 != 0 {
		buf = buf[1:]
	}
	mem := (*[16]uint64)(unsafe.Pointer(&buf[0]))
	failed := false
	for i := range forms {
		for _, err := range slices.Sorted(maps.Keys(check(&forms[i], mem))) {
			fmt.Printf("%s: %s\n", forms[i].name, err)
			failed = true
		}
	}
	if failed {
		os.Exit(1)
	}
}
