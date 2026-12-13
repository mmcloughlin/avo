package arm64fuzz

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"

	"github.com/mmcloughlin/avo/build"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

var (
	gp = []reg.GPPhysical{
		reg.RAX, reg.RCX, reg.RDX, reg.RBX, reg.RSP, reg.RBP, reg.RSI, reg.RDI,
		reg.R8, reg.R9, reg.R10, reg.R11, reg.R12, reg.R13, reg.R14, reg.R15,
	}
	highBytes = []reg.Register{reg.AH, reg.BH, reg.CH, reg.DH}
	vec       = []reg.VecPhysical{
		reg.X0, reg.X1, reg.X2, reg.X3, reg.X4, reg.X5, reg.X6, reg.X7,
		reg.X8, reg.X9, reg.X10, reg.X11, reg.X12, reg.X13, reg.X14, reg.X15,
	}
)

const sp = 4 // index into gp

// A program is a function that loads all registers and its stack slots from a
// state, executes random instructions, and stores them back. The state is 128
// words: the general-purpose registers, the vector registers and the slots,
// followed by a buffer for memory operands.
const (
	numSlots    = 12
	vecOffset   = 8 * 16
	slotOffset  = vecOffset + 16*16
	bufOffset   = 640 // what the base register points to; used up to 160 bytes either side
	signature   = "func(st *[128]uint64, a, b uint64)"
	maxAttempts = 100
)

// program is a function under construction.
type program struct {
	*build.Context

	rand *rand.Rand
	arch string // to generate for, which only matters to native instructions
	base int    // register that always points to the buffer, as an index into gp

	// Style, so that different optimizations apply to different programs.
	favored   []int // registers used more than others, so that values meet
	promotion bool  // use slots only in ways that let them be promoted to registers
	callEvery int   // one in how many steps is a call; zero for none

	counters map[int]bool // slots that count loop iterations
	depth    int
	labels   int
}

// newProgram builds the program of a seed. Except for the text of native
// instructions, it is the same for each arch.
func newProgram(name string, seed int64, arch string) *program {
	r := rand.New(rand.NewSource(seed))
	p := &program{
		Context:   build.NewContext(),
		rand:      r,
		arch:      arch,
		base:      pick(r, []int{0, 1, 2, 3, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}),
		promotion: r.Intn(3) > 0,
		counters:  map[int]bool{},
	}
	for range r.Intn(5) {
		if f := r.Intn(16); f != sp && f != p.base {
			p.favored = append(p.favored, f)
		}
	}
	if r.Intn(2) == 0 {
		p.callEvery = 4 + r.Intn(20)
	}

	p.Function(name)
	p.SignatureExpr(signature)
	p.AllocLocal(8 * numSlots)
	p.load()
	p.steps(4 + r.Intn(30))
	p.store()
	p.RET()
	return p
}

// pick returns a random element of s.
func pick[T any](r *rand.Rand, s []T) T { return s[r.Intn(len(s))] }

// oneIn returns true once in n times.
func (p *program) oneIn(n int) bool { return p.rand.Intn(n) == 0 }

// load loads the registers and slots.
func (p *program) load() {
	st := gp[p.base]
	tmp := reg.R8
	if tmp == st {
		tmp = reg.R9
	}
	p.MOVQ(operand.NewParamAddr("st", 0), st)
	for s := range numSlots {
		p.MOVQ(operand.Mem{Base: st, Disp: slotOffset + 8*s}, tmp)
		p.MOVQ(tmp, slot(s))
	}
	p.ADDQ(operand.U32(bufOffset), st)
	for i := range 16 {
		if i != sp && i != p.base {
			p.MOVQ(p.stateMem(8*i), gp[i])
		}
		p.MOVOU(p.stateMem(vecOffset+16*i), vec[i])
	}
}

// store stores the registers and slots.
func (p *program) store() {
	tmp := -1
	for i := range 16 {
		if i != sp && i != p.base {
			p.MOVQ(gp[i], p.stateMem(8*i))
			tmp = i
		}
		p.MOVOU(vec[i], p.stateMem(vecOffset+16*i))
	}
	for s := range numSlots {
		p.MOVQ(slot(s), gp[tmp])
		p.MOVQ(gp[tmp], p.stateMem(slotOffset+8*s))
	}
}

// stateMem returns the memory at an offset in the state.
func (p *program) stateMem(offset int) operand.Mem {
	return operand.Mem{Base: gp[p.base], Disp: offset - bufOffset}
}

// slot returns a slot, which are the only locals.
func slot(s int) operand.Mem { return operand.Mem{Base: reg.StackPointer, Disp: 8 * s} }

// family returns a random register that can be overwritten, as an index into gp.
func (p *program) family() int {
	if len(p.favored) > 0 && !p.oneIn(3) {
		return pick(p.rand, p.favored)
	}
	for {
		if i := p.rand.Intn(16); i != sp && i != p.base {
			return i
		}
	}
}

func (p *program) gp() reg.GPPhysical { return gp[p.family()] }

func (p *program) vec() reg.Register { return pick(p.rand, vec) }

// anySlot returns a slot that can be written. Up to 16 bytes there are neither a
// loop counter, which could make a loop endless, nor outside the locals.
func (p *program) anySlot() operand.Mem {
	n := numSlots - 1
	if p.oneIn(2) {
		n = 4
	}
	for {
		if s := p.rand.Intn(n); !p.counters[s] && !p.counters[s+1] {
			return slot(s)
		}
	}
}

var interesting = []uint32{
	0, 1, 2, 7, 8, 16, 0x7f, 0x80, 0xff, 0x100, 0xfff, 0x1000, 0x1001, 0x7fff, 0x8000, 0xffff, 0x10000,
	0xffffff, 0x1000000, 0x7fffffff, 0x80000000, 0x80000001, 0xffffffff, 0xfffffffe, 0xfffff000,
	0xffffff80, 0x55555555, 0x00ff00ff, 0x9e3779b1,
}

// imm returns an immediate of the given size in bits, signed or unsigned.
func (p *program) imm(bits int) operand.Op {
	v := pick(p.rand, interesting)
	if p.oneIn(4) {
		v = p.rand.Uint32()
	}
	signed := p.oneIn(2)
	switch {
	case bits == 8 && signed:
		return operand.I8(int8(v))
	case bits == 8:
		return operand.U8(uint8(v))
	case bits == 16 && signed:
		return operand.I16(int16(v))
	case bits == 16:
		return operand.U16(uint16(v))
	case bits == 64:
		return operand.U64(uint64(v)<<32 | uint64(pick(p.rand, interesting)))
	case signed:
		return operand.I32(int32(v))
	}
	return operand.U32(v)
}

// mem returns a memory operand for an instruction. It may add others to set up
// registers for an address.
func (p *program) mem(opcode string) operand.Mem {
	if p.useSlot(opcode) {
		return p.anySlot()
	}
	disp := p.rand.Intn(200) - 100
	if p.oneIn(2) {
		disp &^= 7
	}
	if opcode == "MOVOA" || p.oneIn(2) {
		return operand.Mem{Base: gp[p.base], Disp: disp &^ 15}
	}
	// Addresses in registers that the instruction may overwrite.
	m := operand.Mem{Base: gp[p.base], Disp: disp}
	if p.oneIn(2) {
		m.Base = p.gp()
		p.MOVQ(gp[p.base], m.Base)
	}
	if p.oneIn(3) {
		return m
	}
	i := p.gp()
	for i == m.Base || i == gp[sp] || i == gp[p.base] {
		i = pick(p.rand, gp) // not only favored ones, as there may be just one
	}
	p.MOVL(operand.U32(uint32(p.rand.Intn(8))), i.As32())
	m.Index, m.Scale = i, pick(p.rand, []uint8{1, 2, 4, 8})
	if p.oneIn(2) {
		m.Disp = 0
	} else {
		m.Disp /= 2
	}
	return m
}

// useSlot returns whether an instruction should have a slot as its memory
// operand. Some uses of a slot prevent the promotion of that slot, or of all.
func (p *program) useSlot(opcode string) bool {
	switch {
	case strings.HasPrefix(opcode, "LEA"):
		return false // addresses on the stack differ from run to run
	case opcode == "MOVOA":
		return false // the stack may not be aligned
	case !p.promotion:
		return p.oneIn(3)
	case slices.Contains([]string{"MOVQ", "ADDQ", "SUBQ", "ANDQ", "ORQ", "XORQ", "CMPQ", "INCQ", "DECQ"}, opcode):
		return !p.oneIn(4)
	case slices.Contains([]string{"MOVL", "ADDL", "CMPL", "MOVB", "MOVW", "MOVLQSX"}, opcode):
		return p.oneIn(20)
	}
	return false
}

// operand returns a random operand of a class for an instruction.
func (p *program) operand(c class, opcode string) operand.Op {
	switch c {
	case classR8:
		return p.gp().As8L()
	case classR8H:
		return pick(p.rand, highBytes)
	case classCL:
		return reg.CL
	case classR16:
		return p.gp().As16()
	case classR32:
		return p.gp().As32()
	case classR64:
		return p.gp()
	case classX:
		return p.vec()
	case classMem:
		return p.mem(opcode)
	case classImm8:
		return p.imm(8)
	case classImm16:
		return p.imm(16)
	case classImm32:
		return p.imm(32)
	case classImm64:
		return p.imm(64)
	}
	panic("unknown operand class")
}

// instruction adds an instruction of the given form.
func (p *program) instruction(f form) {
	ops := make([]operand.Op, len(f.operands))
	for i, c := range f.operands {
		ops[i] = p.operand(c, f.opcode)
	}
	switch f.opcode {
	case "PCALIGN":
		ops[0] = operand.U8(8 << p.rand.Intn(4))
	case "SHLQ", "SHRQ", "SARQ", "ROLQ", "RORQ", "SHLL", "SHRL", "SARL", "ROLL", "RORL", "RORXQ":
		if f.has(classImm8) {
			ops[0] = operand.U8(uint8(p.rand.Intn(256))) // must not be negative
		}
	case "SHLB":
		if f.has(classImm8) {
			ops[0] = operand.U8(uint8(p.rand.Intn(32))) // the arm64 assembler takes no more
		}
	case "BZHIQ", "BEXTRQ":
		// The lowering documents that counts must be below 64, unless loaded
		// just before.
		if f.has(classMem) {
			ops[1] = operand.Mem{Base: gp[p.base], Disp: p.rand.Intn(64)}
		}
		if p.oneIn(2) {
			p.ANDQ(operand.U32(0x3f3f), ops[0])
		} else {
			p.MOVQ(p.imm(32), ops[0])
		}
	case "SHLXQ", "SHRXQ", "SARXQ":
		if !f.has(classMem) && p.oneIn(3) {
			p.MOVQ(p.imm(32), ops[0])
		}
	}
	emit(p.Context, f.opcode, ops...)
}

// try adds what body does if the lowering accepts it. Otherwise it leaves the
// program unchanged and returns false. If body branches to a label, try needs to
// know, but does not add the label.
//
// It finds out with a function of its own, and then runs body again with the
// same random numbers. It always uses arm64, for the same result on each arch.
func (p *program) try(label string, body func()) bool {
	seed := p.rand.Int63()
	saved := *p
	p.Context, p.arch = build.NewContext(), "arm64"
	p.rand = rand.New(rand.NewSource(seed))
	p.Function("try")
	p.AllocLocal(8 * numSlots)
	// The program may have labels around it, with which the lowering is stricter.
	p.Label("start")
	body()
	writesBase := p.writesBase()
	if label != "" {
		p.INCQ(gp[0]) // so that the branch stays
		p.Label(label)
	}
	p.Label("end")
	p.DECQ(gp[0])
	p.JEQ(operand.LabelRef("start"))
	p.JNE(operand.LabelRef("end"))
	p.RET()
	_, err := lower(p.Context)
	ok := err == nil && !writesBase
	*p = saved
	if ok {
		p.rand = rand.New(rand.NewSource(seed))
		body()
		p.rand = saved.rand
	}
	return ok
}

// writesBase reports whether an instruction so far writes the base register.
func (p *program) writesBase() bool {
	f, err := p.Result()
	if err != nil {
		return false
	}
	for _, i := range f.Functions()[0].Instructions() {
		for _, r := range i.OutputRegisters() {
			if r.Kind() == reg.KindGP && r.(reg.Physical).PhysicalIndex() == gp[p.base].PhysicalIndex() {
				return true
			}
		}
	}
	return false
}

// attempt is try until it succeeds, at most maxAttempts times.
func (p *program) attempt(label string, body func()) {
	for range maxAttempts {
		if p.try(label, body) {
			return
		}
	}
	if label != "" { // must be used
		p.CMPQ(p.gp(), p.gp())
		p.JLT(operand.LabelRef(label))
	}
}

func (p *program) newLabel() string {
	p.labels++
	return fmt.Sprintf("l%d", p.labels)
}

// steps adds n random steps.
func (p *program) steps(n int) {
	for range n {
		if p.callEvery > 0 && p.oneIn(p.callEvery) {
			p.call()
		}
		switch k := p.rand.Intn(20); {
		case k < 5:
			p.move()
		case k < 8:
			p.attempt("", func() { p.instruction(pick(p.rand, findForms())) })
		case k < 13:
			p.attempt("", p.idiom)
		case k < 14:
			p.attempt("", p.native)
		case k < 16:
			p.attempt("", func() { p.flags("") })
		case k < 18:
			p.branch()
		case k < 19:
			p.loop()
		default:
			p.attempt("", p.otherMemory)
		}
	}
}

// move adds a 64-bit move between registers and slots.
func (p *program) move() {
	s := p.anySlot()
	switch p.rand.Intn(7) {
	case 0, 1, 2:
		p.MOVQ(s, p.gp())
	case 3, 4:
		p.MOVQ(p.gp(), s)
	case 5:
		p.MOVQ(p.imm(32), s)
	case 6:
		p.MOVQ(p.gp(), p.gp())
	}
}

// otherMemory adds a load of a parameter or a global.
func (p *program) otherMemory() {
	table := operand.Mem{Symbol: operand.Symbol{Name: "table", Static: true}, Base: reg.StaticBase, Disp: p.rand.Intn(56)}
	switch p.rand.Intn(4) {
	case 0:
		p.MOVQ(operand.NewParamAddr("a", 8), p.gp())
	case 1:
		p.ADDL(operand.NewParamAddr("b", 16), p.gp().As32())
	case 2:
		p.MOVQ(table, p.gp())
	case 3:
		p.MOVL(table, p.gp().As32())
	}
}

var conditions = []string{"EQ", "NE", "LT", "LE", "GT", "GE", "CS", "CC", "HI", "LS", "MI", "PL", "OS", "OC"}

// flags adds an instruction that sets flags, and others that use them. If label
// is not empty, the last is a branch there.
func (p *program) flags(label string) {
	if label != "" && p.oneIn(12) {
		p.BTL(operand.U8(uint8(p.rand.Intn(32))), p.gp().As32())
		emit(p.Context, pick(p.rand, []string{"JC", "JCS", "JNC", "JCC"}), operand.LabelRef(label))
		return
	}
	dst := p.gp() // of SETcc, which the lowering merges with clearing the register
	if p.oneIn(3) {
		p.zero(dst)
	}
	f := pick(p.rand, findForms())
	for !f.flags {
		f = pick(p.rand, findForms())
	}
	p.instruction(f)
	for range p.rand.Intn(3) {
		if f := pick(p.rand, findForms()); !f.flags { // or another sets them
			p.instruction(f)
		}
	}
	for range p.rand.Intn(3) {
		cond := pick(p.rand, conditions)
		switch p.rand.Intn(5) {
		case 0:
			emit(p.Context, "CMOVQ"+cond, p.gp(), p.gp())
		case 1:
			emit(p.Context, "CMOVL"+cond, p.gp().As32(), p.gp().As32())
		case 2:
			emit(p.Context, "SET"+cond, dst.As8L())
		case 3:
			p.ADCQ(operand.U8(0), p.gp())
		case 4:
			p.ADCB(operand.U8(0), p.gp().As8L())
		}
	}
	if label != "" {
		emit(p.Context, "J"+pick(p.rand, conditions), operand.LabelRef(label))
	}
}

// zero clears a register in one of several ways.
func (p *program) zero(r reg.GPPhysical) {
	switch p.rand.Intn(4) {
	case 0:
		p.XORQ(r, r)
	case 1:
		p.XORL(r.As32(), r.As32())
	case 2:
		p.MOVQ(operand.U32(0), r)
	case 3:
		p.MOVL(operand.U32(0), r.As32())
	}
}

// branch adds an if statement, perhaps with an else.
func (p *program) branch() {
	if p.depth > 2 {
		return
	}
	p.depth++
	defer func() { p.depth-- }()
	label := p.newLabel()
	p.attempt(label, func() { p.flags(label) })
	p.steps(1 + p.rand.Intn(5))
	if p.oneIn(2) {
		end := p.newLabel()
		p.JMP(operand.LabelRef(end))
		p.Label(label)
		p.steps(1 + p.rand.Intn(4))
		label = end
	}
	p.Label(label)
}

// loop adds a loop that counts its iterations in a slot.
func (p *program) loop() {
	s := 5 + 2*p.depth
	if p.depth > 1 || p.counters[s] {
		return
	}
	p.depth++
	p.counters[s] = true
	defer func() {
		p.depth--
		delete(p.counters, s)
	}()
	p.MOVQ(operand.U32(uint32(1+p.rand.Intn(4))), slot(s))
	label := p.newLabel()
	if p.oneIn(4) {
		p.PCALIGN(operand.U8(16))
	}
	p.Label(label)
	p.steps(1 + p.rand.Intn(7))
	if p.oneIn(2) {
		p.DECQ(slot(s))
	} else {
		r := p.gp()
		p.MOVQ(slot(s), r)
		p.DECQ(r)
		p.MOVQ(r, slot(s))
	}
	p.JNE(operand.LabelRef(label))
}

// call adds a call to callee, which reads and writes the first slots as its
// arguments, records all registers, and overwrites them. So they all have to be
// loaded again.
func (p *program) call() {
	p.CALL(operand.LabelRef("·callee(SB)"))
	p.MOVQ(operand.NewParamAddr("st", 0), gp[p.base])
	p.ADDQ(operand.U32(bufOffset), gp[p.base])
	for i := range 16 {
		p.MOVOU(operand.Mem{Base: gp[p.base], Disp: 8 * (p.rand.Intn(24) - 12)}, vec[i])
		switch {
		case i == sp || i == p.base:
		case p.oneIn(2):
			p.MOVQ(slot(p.rand.Intn(numSlots)), gp[i])
		default:
			p.MOVQ(operand.Mem{Base: gp[p.base], Disp: 8 * (p.rand.Intn(24) - 12)}, gp[i])
		}
	}
}

// idiom adds a sequence of instructions that the lowering may merge, perhaps
// with another in between.
func (p *program) idiom() {
	a, b, t := p.gp(), p.gp(), p.gp()
	maybe := func() {
		if p.oneIn(3) {
			p.instruction(pick(p.rand, findForms()))
		}
	}
	binary := []string{"ADDQ", "SUBQ", "ANDQ", "ORQ", "XORQ"}
	switch p.rand.Intn(8) {
	case 0: // multiply and add
		p.IMULQ(a, t)
		if p.oneIn(2) {
			p.ADDQ(b, t)
		} else {
			p.ADDQ(t, b)
		}
		maybe()
		if p.oneIn(2) {
			p.MOVQ(p.anySlot(), t)
		}
	case 1, 2: // shift of a copy by a copy
		if p.oneIn(2) {
			p.MOVQ(a, reg.RCX)
			maybe()
		}
		if p.oneIn(2) {
			p.MOVQ(b, t)
			maybe()
		}
		f := pick(p.rand, findForms())
		for !f.has(classCL) {
			f = pick(p.rand, findForms())
		}
		dst := map[class]operand.Op{classR8: t.As8L(), classCL: t.As8L(), classR32: t.As32(), classR64: t}[f.operands[1]]
		emit(p.Context, f.opcode, reg.CL, dst)
		maybe()
		switch p.rand.Intn(4) {
		case 0:
			p.MOVQ(p.anySlot(), reg.RCX)
		case 1:
			p.MOVL(a.As32(), reg.ECX)
		case 2:
			p.MOVB(a.As8L(), reg.CL)
		}
	case 3: // extraction of a byte
		p.MOVQ(a, t)
		maybe()
		emit(p.Context, pick(p.rand, []string{"SHLQ", "SHRQ", "SARQ", "ROLQ", "RORQ"}), operand.U8(uint8(p.rand.Intn(70))), t)
		maybe()
		p.MOVBQZX(t.As8L(), t)
	case 4:
		p.MOVL(a.As32(), t.As32())
		p.SHRL(operand.U8(uint8(p.rand.Intn(33))), t.As32())
		p.MOVBLZX(t.As8L(), t.As32())
	case 5: // operation on a slot by way of a register
		s := p.anySlot()
		p.MOVQ(s, t)
		emit(p.Context, pick(p.rand, binary), a, t)
		maybe()
		p.MOVQ(t, s)
	case 6: // operation on a slot
		ops := []operand.Op{p.anySlot(), pick(p.rand, []operand.Op{a, b})}
		switch p.rand.Intn(3) {
		case 0:
			slices.Reverse(ops)
		case 1:
			ops = []operand.Op{p.imm(32), ops[0]}
		}
		emit(p.Context, pick(p.rand, binary), ops...)
	case 7: // adjacent vector moves
		m := operand.Mem{Base: gp[p.base], Disp: 16 * (p.rand.Intn(10) - 5)}
		if p.oneIn(2) {
			p.MOVUPS(m, p.vec())
			p.MOVOU(m.Offset(16), p.vec())
		} else {
			p.MOVOU(p.vec(), m)
			p.MOVUPS(p.vec(), m.Offset(16))
		}
	}
}

// native adds text for either architecture with the same effect.
func (p *program) native() {
	a, b, d := p.gp(), p.gp(), p.gp()
	if a == b || a == d || b == d {
		return
	}
	x, y := p.vec(), p.vec()
	base := gp[p.base]
	add := func(amd64, arm64 string, reads, writes []operand.Op) {
		if p.arch == "amd64" {
			p.AMD64(amd64, reads, writes)
		} else {
			p.ARM64(arm64, reads, writes)
		}
	}
	switch p.rand.Intn(8) {
	case 0:
		add("LEAQ (%0)(%1*1), %2", "ADD %1, %0, %2", []operand.Op{a, b}, []operand.Op{d})
	case 1:
		add("XORQ %0, %1", "EOR %0, %1, %1", []operand.Op{a, d}, []operand.Op{d})
	case 2:
		add("MOVQ %0, 24(%1)", "MOVD %0, 24(%1)", []operand.Op{a, base}, nil)
	case 3:
		p.MOVQ(base, a)
		add("MOVQ (%0), %2; ADDQ $8, %1", "MOVD.P 8(%0), %2", []operand.Op{a}, []operand.Op{a, d})
	case 4:
		add("MOVQ %1, %2; CMPQ %0, %1; CMOVQCS %0, %2", "CMP %1, %0; CSEL LO, %0, %1, %2", []operand.Op{a, b}, []operand.Op{d})
	case 5:
		add("PXOR %0, %1", "VEOR %0.B16, %1.B16, %1.B16", []operand.Op{x, y}, []operand.Op{y})
	case 6:
		add("MOVOU %0, 16(%1)", "FMOVQ %F0, 16(%1)", []operand.Op{x, base}, nil)
	case 7:
		add("MOVQ 8(%0), %1; MOVQ 16(%0), %2", "LDP 8(%0), (%1, %2)", []operand.Op{base}, []operand.Op{a, b})
	}
}
