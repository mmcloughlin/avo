package inst_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/cpu"

	"github.com/mmcloughlin/avo/internal/inst"
	"github.com/mmcloughlin/avo/internal/test"
)

// TestActionsOnCPU checks the registers that instructions are said to read and
// write against what the CPU does. Register allocation relies on them. It covers
// the forms that this CPU supports, short of AVX-512.
func TestActionsOnCPU(t *testing.T) {
	if !cpu.X86.HasAVX {
		t.Skip("require AVX")
	}

	var forms, asm bytes.Buffer
	fmt.Fprintf(&forms, "package main\n\nvar forms = []form{\n")
	fmt.Fprintf(&asm, "#include \"textflag.h\"\n")
	var stubs bytes.Buffer
	n := 0
	for _, i := range inst.Instructions {
		if !cpuTestable(i.Opcode) {
			continue
		}
		for _, f := range i.Forms {
			c, ok := newCPUForm(i.Opcode, f)
			if !ok {
				continue
			}
			name := fmt.Sprintf("f%d", n)
			n++
			fmt.Fprintf(&stubs, "func %s(in, out *state)\n", name)
			fmt.Fprintf(&forms, "{name: %q, run: %s, mem: %v, in: %s, out: %s},\n",
				i.Opcode+" "+strings.Join(f.Signature(), ", "), name, c.mem, c.in, c.out)
			c.function(&asm, name)
		}
	}
	fmt.Fprintf(&forms, "}\n\n")
	t.Logf("checking %d forms", n)
	if n == 0 {
		t.Fatal("no forms to check")
	}

	main, err := os.ReadFile("testdata/cpu/main.go")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, content := range map[string][]byte{
		"go.mod":      []byte("module cpu\n\ngo 1.23\n"),
		"main.go":     main,
		"forms.go":    append(forms.Bytes(), stubs.Bytes()...),
		"asm_amd64.s": asm.Bytes(),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(test.GoTool(), "run", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}

// cpuTestable reports whether an instruction can run in the test: it has to
// return, with the same results every time, and only use the memory it is given.
func cpuTestable(opcode string) bool {
	if slices.Contains([]string{"XGETBV", "XLAT", "CALL", "LEAVEQ", "LEAVEW", "ADJSP", "LDMXCSR", "VLDMXCSR", "STMXCSR", "VSTMXCSR", "CPUID", "SYSCALL", "PCALIGN"}, opcode) {
		return false
	}
	for _, prefix := range []string{
		"J", "RET", "PUSH", "POP", "INT", "UD", "HLT", "CLD", "STD", "PAUSE", // control flow and processor state
		"RDRAND", "RDSEED", "RDTSC", "MONITOR", "MWAIT", "XABORT", "XBEGIN", "XEND", "XTEST",
		"DIV", "IDIV", // may fault
		"VZERO",                                                         // clears registers whether or not they are in use
		"BT", "MASKMOV", "VMASKMOV", "VPMASKMOV", "VGATHER", "VPGATHER", // may access other memory
	} {
		if strings.HasPrefix(opcode, prefix) {
			return false
		}
	}
	return true
}

// cpuISA is whether the CPU supports each instruction set that can be told.
var cpuISA = map[string]bool{
	"ADX":       cpu.X86.HasADX,
	"AES":       cpu.X86.HasAES,
	"AVX":       cpu.X86.HasAVX,
	"AVX2":      cpu.X86.HasAVX2,
	"BMI":       cpu.X86.HasBMI1,
	"BMI2":      cpu.X86.HasBMI2,
	"CMOV":      true,
	"FMA3":      cpu.X86.HasFMA,
	"MMX+":      true,
	"PCLMULQDQ": cpu.X86.HasPCLMULQDQ,
	"POPCNT":    cpu.X86.HasPOPCNT,
	"SSE":       true,
	"SSE2":      true,
	"SSE3":      cpu.X86.HasSSE3,
	"SSE4.1":    cpu.X86.HasSSE41,
	"SSE4.2":    cpu.X86.HasSSE42,
	"SSSE3":     cpu.X86.HasSSSE3,
}

// cpuState is the bits of the registers that a form reads or writes.
type cpuState struct {
	gp [14]uint64
	y  [16][4]uint64
}

func (s cpuState) String() string {
	return strings.ReplaceAll(fmt.Sprintf("state{gp: %#v, y: %#v}", s.gp, s.y), "0x0", "0")
}

var cpuGP = []string{"AX", "CX", "DX", "BX", "SI", "DI", "R8", "R9", "R10", "R11", "R12", "R13", "R14", "R15"}

// cpuForm is an instruction form with registers chosen for its operands.
type cpuForm struct {
	text    string
	mem     bool
	in, out cpuState
}

func newCPUForm(opcode string, f inst.Form) (*cpuForm, bool) {
	for _, isa := range f.ISA {
		if !cpuISA[isa] {
			return nil, false
		}
	}
	c := &cpuForm{}
	gp := []string{"BX", "SI", "DI", "R8", "R9"}
	vec := 1
	var args []string
	for _, op := range f.Operands {
		switch t := op.Type; t {
		case "1", "3":
			args = append(args, "$"+t)
		case "r8", "r16", "r32", "r64":
			if t == "r32" && slices.Contains([]string{"MOVD", "MOVDQ2Q", "MOVQ"}, opcode) && f.Operands[len(f.Operands)-1].Type == "xmm" {
				return nil, false // the Go assembler makes these 64-bit moves
			}
			name := gp[0]
			gp = gp[1:]
			c.addGP(name, t, op.Action)
			if t == "r8" {
				name = map[string]string{"BX": "BL", "SI": "SIB", "DI": "DIB", "R8": "R8B", "R9": "R9B"}[name]
			}
			args = append(args, name)
		case "al", "cl":
			args = append(args, strings.ToUpper(t))
			c.addImplicit(t, op.Action)
		case "ax", "eax", "rax":
			args = append(args, "AX")
			c.addImplicit(t, op.Action)
		case "xmm0":
			args = append(args, "X0")
			c.addImplicit(t, op.Action)
		case "xmm", "ymm":
			args = append(args, fmt.Sprintf("%s%d", strings.ToUpper(t[:1]), vec))
			c.addVec(vec, t, op.Action)
			vec++
		default:
			switch {
			case strings.HasPrefix(t, "imm"):
				args = append(args, "$1")
			case slices.Contains([]string{"m8", "m16", "m32", "m64", "m128", "m256"}, t):
				args = append(args, "(R13)")
				c.mem = true
				c.addGP("R13", "r64", inst.R)
			default:
				return nil, false
			}
		}
	}
	for _, op := range f.ImplicitOperands {
		if !c.addImplicit(op.Register, op.Action) {
			return nil, false
		}
	}
	if strings.HasPrefix(opcode, "V") {
		// These clear the rest of a vector register they write, which avo does
		// not take into account (issue 128).
		for r, y := range c.out.y {
			if y[0] != 0 {
				c.out.y[r] = [4]uint64{1<<64 - 1, 1<<64 - 1, 1<<64 - 1, 1<<64 - 1}
			}
		}
	}
	c.text = opcode + " " + strings.Join(args, ", ")
	return c, true
}

// addGP adds a general-purpose register operand of type r8, r16, r32 or r64.
func (c *cpuForm) addGP(name, typ string, a inst.Action) {
	r := slices.Index(cpuGP, name)
	mask := map[string]uint64{"r8": 0xff, "r16": 0xffff, "r32": 0xffffffff, "r64": 1<<64 - 1}[typ]
	if a.Read() {
		c.in.gp[r] |= mask
	}
	if a.Write() {
		if typ == "r32" {
			mask = 1<<64 - 1 // clears the upper half
			if a.Read() {
				// CMPXCHGL and CMOV may leave all of it alone. This is safe: no
				// other register can be given the upper half while the lower half
				// is in use.
				c.in.gp[r] = mask
			}
		}
		c.out.gp[r] |= mask
	}
}

func (c *cpuForm) addVec(r int, typ string, a inst.Action) {
	for j := range map[string]int{"xmm": 2, "ymm": 4}[typ] {
		if a.Read() {
			c.in.y[r][j] = 1<<64 - 1
		}
		if a.Write() {
			c.out.y[r][j] = 1<<64 - 1
		}
	}
}

// addImplicit adds a register by its Intel name. It reports whether the test
// knows it.
func (c *cpuForm) addImplicit(name string, a inst.Action) bool {
	if name == "xmm0" {
		c.addVec(0, "xmm", a)
		return true
	}
	switch {
	case slices.Contains([]string{"al", "cl", "dl", "bl"}, name):
		c.addGP(strings.ToUpper(name[:1])+"X", "r8", a)
	case slices.Contains([]string{"ax", "cx", "dx", "bx"}, name):
		c.addGP(strings.ToUpper(name), "r16", a)
	case slices.Contains([]string{"eax", "ecx", "edx", "ebx"}, name):
		c.addGP(strings.ToUpper(name[1:]), "r32", a)
	case slices.Contains([]string{"rax", "rcx", "rdx", "rbx"}, name):
		c.addGP(strings.ToUpper(name[1:]), "r64", a)
	default:
		return false
	}
	return true
}

// function writes a function that loads all registers from a state, executes the
// instruction, and stores all registers to another state.
func (c *cpuForm) function(w *bytes.Buffer, name string) {
	const vec = 128 // offset of the vector registers
	fmt.Fprintf(w, "\nTEXT ·%s(SB), NOSPLIT, $16-16\n\tXORL AX, AX\n\tMOVQ in+0(FP), AX\n", name)
	for r := range 16 {
		fmt.Fprintf(w, "\tVMOVDQU %d(AX), Y%d\n", vec+32*r, r)
	}
	for r := len(cpuGP) - 1; r >= 0; r-- {
		fmt.Fprintf(w, "\tMOVQ %d(AX), %s\n", 8*r, cpuGP[r])
	}
	fmt.Fprintf(w, "\t%s\n\tMOVQ AX, 0(SP)\n\tMOVQ out+8(FP), AX\n", c.text)
	for r := 1; r < len(cpuGP); r++ {
		fmt.Fprintf(w, "\tMOVQ %s, %d(AX)\n", cpuGP[r], 8*r)
	}
	fmt.Fprintf(w, "\tMOVQ 0(SP), CX\n\tMOVQ CX, 0(AX)\n")
	for r := range 16 {
		fmt.Fprintf(w, "\tVMOVDQU Y%d, %d(AX)\n", r, vec+32*r)
	}
	fmt.Fprintf(w, "\tVZEROUPPER\n\tRET\n")
}
