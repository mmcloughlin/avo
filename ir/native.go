package ir

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

// NativeOpcode is the Opcode of every instruction that has Native set. It is
// no real opcode, so that passes which match opcodes leave these alone.
const NativeOpcode = "NATIVE"

// Native is an instruction written as Go assembly for one architecture.
type Native struct {
	Arch string // GOARCH
	// Text is one instruction, or several separated by semicolons, in which %0,
	// %1 and so on stand for the instruction's operands.
	Text string
}

var (
	placeholder = regexp.MustCompile(`%(F?)([0-9]+)`)
	mnemonic    = regexp.MustCompile(`^[A-Z][A-Z0-9_.]*$`)

	// writeback matches the mnemonics that update their base register. address
	// matches the operands that form an address, which are alone in parentheses
	// but for a scale or extension. The first is the base.
	writeback = regexp.MustCompile(`\.[PW]$`)
	address   = regexp.MustCompile(`\(\s*%([0-9]+)[^(),%]*\)`)

	// Registers and control flow that the register allocator would not see.
	nativeRegister = map[string]*regexp.Regexp{
		"amd64": regexp.MustCompile(`\b([ABCD][XLH]|[SD]IB?|[SB]PB?|R[0-9]+[BWL]?|[XYZMK][0-9]+|FP|PC)\b`),
		"arm64": regexp.MustCompile(`\b(([RFVZP]|PN)[0-9]+|R[0-9]+_[A-Z]+|RSP|SP|FP|LR|PC|g)\b|\b([RFVZP]|PN)\(`),
	}
	nativeBranch = map[string]*regexp.Regexp{
		"amd64": regexp.MustCompile(`^(J[A-Z]+|L?CALL|LJMP|DUFF[A-Z]+|I?RET[A-Z]*|LOOP[A-Z]*|SYS(CALL|ENTER|EXIT|RET)[A-Z0-9]*|XBEGIN|XABORT)$`),
		"arm64": regexp.MustCompile(`^(B|BL|BR|BLR|B(EQ|NE|CS|HS|CC|LO|MI|PL|VS|VC|HI|LS|GE|LT|GT|LE)|CBN?ZW?|TBN?Z|JMP|CALL|RET|ERET|DRPS|SVC|HVC|SMC|DUFF[A-Z]+)$`),
	}

	// Pointer authentication, which changes registers that the text does not
	// name: the link register, or R17.
	nativePointerAuth = regexp.MustCompile(`^(PAC|AUT|XPAC)`)

	// Instructions whose result is a constant if all registers they read are the
	// same one. Not floating-point subtraction or comparison, because of NaN.
	nativeConstant = map[string]*regexp.Regexp{
		"amd64": regexp.MustCompile(`^((XOR|SUB)[BWLQ]|V?P?ANDN(PS|PD|[LQD])?|V?XORP[SD]|V?PXOR[DQ]?|V?PSUBU?S?[BWLDQ]|V?PCMP(EQ|GT)[BWLDQ]|KXN?OR[BWDQ]|KANDN[BWDQ])$`),
		"arm64": regexp.MustCompile(`^((EOR|EON|SUB|BIC|ORN)W?|V(EOR|SUB|BIC|ORN|CMEQ))$`),
	}
	nativeTernary = regexp.MustCompile(`^VPTERNLOG[DQ] \$(0|0x00|255|0x[fF][fF]), *(%[0-9]+), *(%[0-9]+), *(%[0-9]+)$`)

	// Instructions that only read their last operand if it is a register. IMUL
	// is one if it has no other operand.
	nativeReadOnly = map[string]*regexp.Regexp{
		"amd64": regexp.MustCompile(`^(BT[WLQ]|CMP[BWLQ]|TEST[BWLQ]|V?U?COMIS[SD]|I?DIV[BWLQ]|MUL[BWLQ]|K(OR)?TEST[BWDQ]|V?PTEST|VTESTP[SD]|V?MASKMOVDQU|MASKMOVOU|V?PCMP[EI]STR[IM]|PTWRITE[LQ]|WR[FG]SBASE[LQ]|UMWAIT|TPAUSE|UMONITOR)$`),
		"arm64": regexp.MustCompile(`^((CMP|CMN|TST)W?|FCMPE?[SD]|DC|IC|AT|TLBI|SYS|MSR)$`),
	}

	// Instructions that write operands other than the last.
	nativeExchange = regexp.MustCompile(`^(XCHG|XADD)[BWLQ]$`)
	nativeCompare  = regexp.MustCompile(`^CMP[PS][SD]$`) // the last is the predicate
	nativeGather   = regexp.MustCompile(`^VP?GATHER[DQ](PS|PD|D|Q)$`)
	nativeScatter  = regexp.MustCompile(`^VP?SCATTER[DQ](PS|PD|D|Q)$`)
	nativeSwap     = regexp.MustCompile(`^CASP?(A|L|AL)?[BHWD]$`) // only reads the last

	// Lists of arm64 vector registers and the pairs of CASP, which must be
	// consecutive, once their registers are filled in.
	registerList = regexp.MustCompile(`\[(V[0-9]+[^\[\]]*,[^\[\]]*)\]`)
	registerPair = regexp.MustCompile(`\((R[0-9]+, *R[0-9]+)\)`)
	listedNumber = regexp.MustCompile(`\b[VR]([0-9]+)`)

	// A range of registers, as in "V4FMADDPS (%0), [%1-%2], %3".
	registerRange = regexp.MustCompile(`\[[^\]]*%[^\]]*-[^\]]*\]`)

	// Instructions that move the stack pointer, and assembler directives.
	nativeStack     = regexp.MustCompile(`^((PUSH|POP)[AF]?[WLQ]?|ADJSP|ENTER|LEAVE[WLQ]?)$`)
	nativeDirective = regexp.MustCompile(`^(TEXT|DATA|GLOBL|FUNCDATA|PCDATA)$`)
	nativeAlign     = regexp.MustCompile(`^PCALIGN(MAX)?$`)
)

// NewNative builds an instruction written as text for arch, which reads and
// writes the given registers. They become its operands, reads first.
func NewNative(arch, text string, reads, writes []operand.Op) (*Instruction, error) {
	i := &Instruction{
		Opcode:   NativeOpcode,
		Operands: slices.Concat(reads, writes),
		Inputs:   slices.Clone(reads),
		Outputs:  slices.Clone(writes),
		Native:   &Native{Arch: arch, Text: text},
	}
	if err := i.Native.check(reads, writes); err != nil {
		return nil, fmt.Errorf("%s instruction %q: %w", arch, text, err)
	}
	return i, nil
}

func (n *Native) check(reads, writes []operand.Op) error {
	ops := slices.Concat(reads, writes)
	for _, op := range ops {
		if err := n.checkRegister(op); err != nil {
			return err
		}
	}
	if err := n.checkStatements(); err != nil {
		return err
	}
	if err := n.checkPlaceholders(operandRegisters(ops)); err != nil {
		return err
	}
	if err := n.checkWriteback(operandRegisters(ops), operandRegisters(writes)); err != nil {
		return err
	}
	if err := n.checkReads(operandRegisters(reads), operandRegisters(writes)); err != nil {
		return err
	}
	return n.checkWrites(operandRegisters(ops), operandRegisters(writes))
}

// operandRegisters returns the operands that are registers.
func operandRegisters(ops []operand.Op) []reg.Register {
	var rs []reg.Register
	for _, op := range ops {
		if r, ok := op.(reg.Register); ok {
			rs = append(rs, r)
		}
	}
	return rs
}

// checkRegister reports whether op is a register that n can use.
func (n *Native) checkRegister(op operand.Op) error {
	r, ok := op.(reg.Register)
	if !ok {
		return fmt.Errorf("operand %v is not a register", op)
	}
	k := r.Kind()
	if k != reg.KindGP && k != reg.KindVector && k != reg.KindOpmask || r.Asm() == "SP" {
		return fmt.Errorf("cannot use %s as an operand", r.Asm())
	}
	if n.Arch != "arm64" {
		return nil
	}
	if k == reg.KindOpmask || r.Mask() == reg.S8H.Mask() {
		return fmt.Errorf("arm64 has no equivalent of register %s", r.Asm())
	}
	if k == reg.KindGP && r.Size() != 8 {
		// The text names all of the register. What the rest of it holds is
		// undefined for a narrower operand that is read, and one that is
		// written need not be extended as avo expects.
		return fmt.Errorf("arm64 needs a 64-bit register, not the %d bytes of %s; extend it and use As64", r.Size(), r.Asm())
	}
	if k == reg.KindVector && r.Size() > 16 {
		return fmt.Errorf("arm64 vector registers have 16 bytes, not the %d of %s", r.Size(), r.Asm())
	}
	return nil
}

// checkStatements checks that the text is only instructions that do not branch.
func (n *Native) checkStatements() error {
	if strings.ContainsAny(n.Text, "\n\r") {
		return errors.New("must be a single line")
	}
	if strings.Contains(n.Text, "//") || strings.Contains(n.Text, "/*") {
		return errors.New("must not contain a comment")
	}
	for _, s := range n.statements() {
		op, _, _ := strings.Cut(s, " ")
		if !mnemonic.MatchString(op) {
			return fmt.Errorf("%q is not an instruction name", op)
		}
		if base, _, _ := strings.Cut(op, "."); nativeBranch[n.Arch].MatchString(base) {
			return fmt.Errorf("%s would hide control flow from the register allocator", op)
		}
		if n.Arch == "amd64" && nativeStack.MatchString(op) {
			return fmt.Errorf("%s would move the stack pointer", op)
		}
		if n.Arch == "arm64" && nativePointerAuth.MatchString(op) {
			return fmt.Errorf("%s would change a register that it does not name", op)
		}
		if nativeAlign.MatchString(op) {
			// The amd64 assembler mishandles a jump to one. A pass checks for
			// that, but knows only avo's.
			return fmt.Errorf("%s must be added with avo's PCALIGN, before any label", op)
		}
		if nativeDirective.MatchString(op) {
			return fmt.Errorf("%s is a directive, not an instruction", op)
		}
	}
	return nil
}

// checkPlaceholders checks that the text names registers only as operands.
func (n *Native) checkPlaceholders(ops []reg.Register) error {
	if m := registerRange.FindString(n.Text); m != "" {
		return fmt.Errorf("%s uses registers between the two it names, which the register allocator would not see", m)
	}
	var used []reg.Register
	for _, m := range placeholder.FindAllStringSubmatch(n.Text, -1) {
		idx := index(m[2])
		if idx >= len(ops) {
			return fmt.Errorf("%s has no operand: there are %d", m[0], len(ops))
		}
		if m[1] != "" && (n.Arch != "arm64" || ops[idx].Kind() != reg.KindVector) {
			return fmt.Errorf("%s is only for arm64 vector registers", m[0])
		}
		used = append(used, ops[idx])
	}
	rest := placeholder.ReplaceAllString(n.Text, "")
	if strings.Contains(rest, "%") {
		return errors.New("% must be followed by an operand number")
	}
	if r := nativeRegister[n.Arch].FindString(rest); r != "" {
		return fmt.Errorf("names register %s; pass it as an operand", r)
	}

	// An amd64 instruction may use a fixed register without naming it. On
	// arm64 that cannot work, since the printer picks the register's name.
	for idx, r := range ops {
		if n.Arch == "arm64" && !slices.Contains(used, r) {
			return fmt.Errorf("operand %%%d is not used", idx)
		}
	}
	return nil
}

// checkWriteback checks that the base register of an arm64 pre- or post-indexed
// access, which the access updates, is among the writes.
func (n *Native) checkWriteback(ops, writes []reg.Register) error {
	if n.Arch != "arm64" {
		return nil
	}
	for _, s := range n.statements() {
		op, operands, _ := strings.Cut(s, " ")
		if !writeback.MatchString(op) {
			continue
		}
		m := address.FindStringSubmatch(operands)
		if m == nil {
			return fmt.Errorf("%s has no base register operand, as in (%%0)", op)
		}
		if !slices.Contains(writes, ops[index(m[1])]) {
			return fmt.Errorf("%s updates its base register %%%s, which must be in both the reads and the writes", op, m[1])
		}
	}
	return nil
}

// checkReads checks that the registers an instruction certainly reads are among
// the reads, or were written by an earlier instruction of the text. Otherwise
// the register allocator would take them to hold nothing beforehand, and could
// use them for something else.
//
// Those are the registers that form an address and all operands but the last,
// and the last too if the instruction is known not to write it, as for CMP.
// Otherwise the last may be read too, as by BFI or ADDQ, which only the author
// knows.
func (n *Native) checkReads(reads, writes []reg.Register) error {
	ops := slices.Concat(reads, writes)
	set := map[reg.ID]bool{}
	for _, r := range reads {
		set[r.ID()] = true
	}
	for _, s := range n.statements() {
		for _, m := range address.FindAllStringSubmatch(s, -1) {
			if !set[ops[index(m[1])].ID()] {
				return fmt.Errorf("%q reads %%%s for its address, so it must be in the reads", s, m[1])
			}
		}
		for _, m := range placeholder.FindAllStringSubmatch(n.sources(s), -1) {
			if !set[ops[index(m[2])].ID()] {
				return fmt.Errorf("%q reads %s, so it must be in the reads", s, m[0])
			}
		}
		// Any other operand is a write, which this instruction may have made.
		for _, m := range placeholder.FindAllStringSubmatch(s, -1) {
			set[ops[index(m[2])].ID()] = true
		}
	}
	return nil
}

// checkWrites checks that the registers an instruction writes are among the
// writes. Otherwise the register allocator would take them to keep their values.
// It may take one that is only read for written, if the instruction is not known
// here. Listing that among the writes too does no harm.
func (n *Native) checkWrites(ops, writes []reg.Register) error {
	set := map[reg.ID]bool{}
	for _, r := range writes {
		set[r.ID()] = true
	}
	for _, s := range n.statements() {
		for _, dst := range n.results(s) {
			dst = address.ReplaceAllString(dst, "") // memory
			for _, m := range placeholder.FindAllStringSubmatch(dst, -1) {
				if !set[ops[index(m[2])].ID()] {
					return fmt.Errorf("%q writes %s, so it must be in the writes; if it is only read, list it in both", s, m[0])
				}
			}
		}
	}
	return nil
}

// results returns the operands that an instruction writes: the last, for most.
func (n *Native) results(s string) []string {
	op, list, last := splitOperands(s)
	op, _, _ = strings.Cut(op, ".")
	if n.Arch == "arm64" {
		switch {
		case nativeSwap.MatchString(op) && len(list) > 0:
			return list[:1]
		case nativeReadOnly[n.Arch].MatchString(op):
			return nil
		}
		return []string{last}
	}
	switch {
	case nativeReadOnly[n.Arch].MatchString(op), strings.HasPrefix(op, "IMUL") && len(list) == 0:
		return nil
	case nativeExchange.MatchString(op), nativeGather.MatchString(op):
		return append(list, last) // a gather clears its mask
	case len(list) == 2 && strings.HasPrefix(op, "MULX"):
		return []string{list[1], last}
	case len(list) == 2 && (nativeCompare.MatchString(op) || nativeScatter.MatchString(op)):
		return list[1:]
	}
	return []string{last}
}

// sources returns the operands that an instruction reads for certain: all but
// the last, and that too if it is not a result. It returns none if the result is
// a constant whatever they hold, as for "VEOR %0.B16, %0.B16, %0.B16".
func (n *Native) sources(s string) string {
	op, list, last := splitOperands(s)
	if strings.HasPrefix(op, "MULX") && len(list) == 2 {
		list = list[:1] // the only instruction with two separate results
	}
	if n.constant(s, op, list, last) {
		return ""
	}
	if !slices.Contains(n.results(s), last) {
		list = append(list, last)
	}
	return strings.Join(list, ", ")
}

// splitOperands splits an instruction into its opcode, its operands but the
// last, and the last.
func splitOperands(s string) (op string, list []string, last string) {
	op, operands, _ := strings.Cut(s, " ")
	depth, start := 0, 0
	for i, c := range operands {
		switch c {
		case '(', '[':
			depth++
		case ')', ']':
			depth--
		case ',':
			if depth == 0 {
				list = append(list, strings.TrimSpace(operands[start:i]))
				start = i + 1
			}
		}
	}
	return op, list, strings.TrimSpace(operands[start:])
}

// constant reports whether the result of instruction s does not depend on the
// registers it reads, its operands being list and last.
func (n *Native) constant(s, op string, list []string, last string) bool {
	if m := nativeTernary.FindStringSubmatch(s); m != nil && n.Arch == "amd64" {
		return m[2] == m[3] && m[3] == m[4]
	}
	if !nativeConstant[n.Arch].MatchString(op) {
		return false
	}
	switch len(list) {
	case 1: // the last is read too
		return list[0] == last
	case 2:
		return list[0] == list[1]
	}
	return false
}

// index parses the number of an operand. Absurd ones stay out of range.
func index(digits string) int {
	n := 0
	for _, d := range digits {
		n = min(n*10+int(d-'0'), 1<<20)
	}
	return n
}

func (n *Native) statements() []string {
	parts := strings.Split(n.Text, ";")
	for i := range parts {
		parts[i] = strings.TrimSpace(parts[i])
	}
	return parts
}

// Format returns the instructions, as opcodes and operands, with ops filled in,
// for a printer of assembly for arch. name returns a register's name; view is
// 'F' if its F name is wanted, and otherwise 0.
func (n *Native) Format(arch string, ops []operand.Op, name func(r reg.Register, view byte) string) ([][2]string, error) {
	if arch != n.Arch {
		return nil, fmt.Errorf("%s instruction %q in %s output: generate one architecture per run and test Target", n.Arch, n.Text, arch)
	}
	rs := operandRegisters(ops)
	var lines [][2]string
	for _, s := range n.statements() {
		s = placeholder.ReplaceAllStringFunc(s, func(p string) string {
			m := placeholder.FindStringSubmatch(p)
			var view byte
			if m[1] != "" {
				view = m[1][0]
			}
			return name(rs[index(m[2])], view)
		})
		if arch == "arm64" {
			if err := checkConsecutive(s); err != nil {
				return nil, fmt.Errorf("arm64 instruction %q: %w", n.Text, err)
			}
		}
		op, operands, _ := strings.Cut(s, " ")
		lines = append(lines, [2]string{op, strings.TrimSpace(operands)})
	}
	return lines, nil
}

// checkConsecutive checks that the registers of each vector register list of
// arm64 instruction s, and of each pair of a CASP, are consecutive. The register
// allocator does not know that they must be.
func checkConsecutive(s string) error {
	lists := registerList.FindAllStringSubmatch(s, -1)
	if strings.HasPrefix(s, "CASP") {
		for _, m := range registerPair.FindAllStringSubmatch(s, -1) {
			if index(listedNumber.FindStringSubmatch(m[1])[1])%2 != 0 {
				return fmt.Errorf("the first register of (%s) must be even; use physical registers", m[1])
			}
			lists = append(lists, m)
		}
	}
	for _, l := range lists {
		prev := -1
		for _, m := range listedNumber.FindAllStringSubmatch(l[1], -1) {
			k := index(m[1])
			if prev >= 0 && k != (prev+1)%32 {
				return fmt.Errorf("the registers of %s must be consecutive; use physical registers", l[0])
			}
			prev = k
		}
	}
	return nil
}
