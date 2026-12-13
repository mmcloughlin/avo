package arm64fuzz

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/pass"
	"github.com/mmcloughlin/avo/printer"
	"github.com/mmcloughlin/avo/reg"
)

// class is a kind of operand.
type class int

const (
	classR8 class = iota
	classR8H
	classCL
	classR16
	classR32
	classR64
	classX
	classMem
	classImm8
	classImm16
	classImm32
	classImm64
)

const numClasses = int(classImm64) + 1

// sample returns an operand of class c, different for each position in an
// instruction unless there is only one.
func (c class) sample(pos int) operand.Op {
	r := gp[[]int{0, 3, 2}[pos]]
	switch c {
	case classR8:
		return r.As8L()
	case classR8H:
		return highBytes[pos]
	case classCL:
		return reg.CL
	case classR16:
		return r.As16()
	case classR32:
		return r.As32()
	case classR64:
		return r
	case classX:
		return vec[pos]
	case classMem:
		return operand.Mem{Base: reg.RSI, Disp: 16}
	case classImm8:
		return operand.U8(3)
	case classImm16:
		return operand.U16(0x1234)
	case classImm32:
		return operand.U32(0x12345)
	case classImm64:
		return operand.U64(0x123456789a)
	}
	panic("unknown operand class")
}

// form is an instruction with the classes of its operands.
type form struct {
	opcode   string
	operands []class
	flags    bool // sets flags that a conditional branch can use
}

func (f form) has(c class) bool { return slices.Contains(f.operands, c) }

// arm64Config turns on everything optional in the lowering, so that forms and
// programs it accepts are accepted with any options.
var arm64Config = printer.Config{Name: "arm64fuzz", ARM64PromoteStackSlots: true, ARM64PairVectorMoves: true}

// compile compiles the functions of c.
func compile(c *build.Context) (*ir.File, error) {
	f, err := c.Result()
	if err != nil {
		return nil, err
	}
	return f, pass.Compile.Execute(f)
}

// lowerFile lowers a compiled file. The printer panics on what it cannot lower,
// which is returned as an error.
func lowerFile(f *ir.File) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("%v", r)
		}
	}()
	return printer.NewARM64Asm(arm64Config).Print(f)
}

// lower compiles the functions of c and checks that they can be lowered.
func lower(c *build.Context) (*ir.File, error) {
	f, err := compile(c)
	if err != nil {
		return nil, err
	}
	_, err = lowerFile(f)
	return f, err
}

// emit adds an instruction by name. Operands it does not have are an error of c.
func emit(c *build.Context, opcode string, ops ...operand.Op) {
	in := make([]reflect.Value, len(ops))
	for i := range ops {
		in[i] = reflect.ValueOf(&ops[i]).Elem()
	}
	reflect.ValueOf(c).MethodByName(opcode).Call(in)
}

// opcodes returns the instructions avo has that can be part of straight-line
// code, with the numbers of operands to try for each.
func opcodes() map[string][]int {
	found := map[string][]int{}
	op := reflect.TypeFor[operand.Op]()
	t := reflect.TypeFor[*build.Context]()
	for m := range t.NumMethod() {
		m := t.Method(m)
		if m.Name != strings.ToUpper(m.Name) || strings.Contains(m.Name, "_") || m.Name[0] == 'J' ||
			slices.Contains([]string{"CALL", "RET", "ARM64", "AMD64"}, m.Name) {
			continue
		}
		n := m.Type.NumIn() - 1
		switch {
		case m.Type.IsVariadic():
			found[m.Name] = []int{1, 2, 3}
		case n <= 3 && (n == 0 || m.Type.In(1) == op):
			found[m.Name] = []int{n}
		}
	}
	return found
}

// findForms returns all instruction forms that the arm64 printer can lower, in
// a fixed order.
var findForms = sync.OnceValue(func() []form {
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		forms []form
	)
	for opcode, arities := range opcodes() {
		if !known(opcode) {
			continue
		}
		wg.Go(func() {
			for _, n := range arities {
				for _, f := range formsOf(opcode, n) {
					mu.Lock()
					forms = append(forms, f)
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	slices.SortFunc(forms, func(a, b form) int {
		if c := strings.Compare(a.opcode, b.opcode); c != 0 {
			return c
		}
		return slices.Compare(a.operands, b.operands)
	})
	return forms
})

// known reports whether the printer knows an opcode, whatever its operands. Most
// are not, which saves trying all their combinations of operands.
func known(opcode string) bool {
	fn := ir.NewFunction("f")
	fn.AddInstruction(&ir.Instruction{Opcode: opcode, Operands: []operand.Op{reg.RAX, reg.RBX}})
	f := ir.NewFile()
	f.AddSection(fn)
	_, err := lowerFile(f)
	return err == nil || !strings.Contains(err.Error(), "unsupported opcode")
}

// formsOf returns the forms of an opcode with n operands that can be lowered.
func formsOf(opcode string, n int) []form {
	total := 1
	for range n {
		total *= numClasses
	}
	var forms []form
	for v := range total {
		f := form{opcode: opcode, operands: make([]class, n)}
		ops := make([]operand.Op, n)
		for i := range ops {
			f.operands[i] = class(v % numClasses)
			v /= numClasses
			ops[i] = f.operands[i].sample(i)
		}
		if opcode == "MOVQ" && f.has(classX) {
			continue // the printer lets these through, but the assembler does not
		}
		if !valid(opcode, ops) || f.has(classCL) && valid(opcode, replace(ops, reg.CL, reg.DL)) {
			continue // or CL is not special
		}
		f.flags = lowers(func(c *build.Context) {
			emit(c, opcode, ops...)
			c.JEQ(operand.LabelRef("end"))
			c.INCQ(reg.RAX)
			c.Label("end")
		})
		if f.flags || lowers(func(c *build.Context) {
			c.CMPQ(reg.RAX, reg.RBX) // for CMOV and the like
			emit(c, opcode, ops...)
		}) {
			forms = append(forms, f)
		}
	}
	return forms
}

// replace returns ops with each from replaced by to.
func replace(ops []operand.Op, from, to operand.Op) []operand.Op {
	ops = slices.Clone(ops)
	for i := range ops {
		if ops[i] == from {
			ops[i] = to
		}
	}
	return ops
}

// valid reports whether avo has an instruction with these operands.
func valid(opcode string, ops []operand.Op) bool {
	c := build.NewContext()
	c.Function("f")
	emit(c, opcode, ops...)
	_, err := c.Result()
	return err == nil
}

// lowers reports whether a function with the given body can be lowered.
func lowers(body func(c *build.Context)) bool {
	c := build.NewContext()
	c.Function("f")
	body(c)
	c.RET()
	_, err := lower(c)
	return err == nil
}
