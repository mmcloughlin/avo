package ir_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/internal/inst"
	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

func TestNewNative(t *testing.T) {
	type ops = []operand.Op
	cases := []struct {
		name   string
		arch   string
		text   string
		reads  ops
		writes ops
		err    string // substring, or empty if valid
	}{
		{"Store", "arm64", "STP (%0, %0), 16(%1)", ops{reg.RAX, reg.RBX}, nil, ""},
		{"Writeback", "arm64", "MOVD.P 8(%0), %2", ops{reg.RAX}, ops{reg.RAX, reg.RBX}, ""},
		{"FView", "arm64", "FLDPQ (%0), (%F1, %F2)", ops{reg.RAX}, ops{reg.X0, reg.X1}, ""},
		{"NotABranch", "arm64", "BIC %0, %1, %2", ops{reg.RAX, reg.RBX}, ops{reg.RCX}, ""},
		{"FixedRegister", "amd64", "BYTE $0x0f; BYTE $0x0d; BYTE $0x0f", ops{reg.RDI}, nil, ""},
		{"HexConstant", "arm64", "MOVD $0xF0, %0", nil, ops{reg.RAX}, ""},

		{"Memory", "arm64", "MOVD %0, %1", ops{operand.Mem{Base: reg.RAX}}, ops{reg.RBX}, "not a register"},
		{"StackPointer", "arm64", "MOVD %0, %1", ops{reg.StackPointer}, ops{reg.RBX}, "cannot use SP"},
		{"Opmask", "arm64", "MOVD %0, %1", ops{reg.K1}, ops{reg.RBX}, "no equivalent"},
		{"HighByte", "arm64", "MOVD %0, %1", ops{reg.AH}, ops{reg.RBX}, "no equivalent"},
		{"WideVector", "arm64", "VMOV %0.B16, %1.B16", ops{reg.Y0}, ops{reg.X1}, "16 bytes"},
		{"PartialWrite", "arm64", "MOVBU (%0), %1", ops{reg.RAX}, ops{reg.BL}, "64-bit register"},
		{"Write32", "arm64", "MOVW (%0), %1", ops{reg.RAX}, ops{reg.EBX}, "64-bit register"},
		{"Read8", "arm64", "ADD $1, %0, %1", ops{reg.AL}, ops{reg.RBX}, "64-bit register"},
		{"Read32", "arm64", "ADD $1, %0, %1", ops{reg.EAX}, ops{reg.RBX}, "64-bit register"},
		{"NarrowAMD64", "amd64", "MOVBLZX %0, %1", ops{reg.AL}, ops{reg.EBX}, ""},
		{"BaseNotWritten", "arm64", "MOVD.P 8(%0), %1", ops{reg.RAX}, ops{reg.RBX}, "updates its base register %0"},
		{"StoreBaseNotWritten", "arm64", "STP.W (%0, %0), 16(%1)", ops{reg.RAX, reg.RBX}, nil, "updates its base register %1"},
		{"StoreBaseWritten", "arm64", "STP.W (%0, %0), 16(%1)", ops{reg.RAX, reg.RBX}, ops{reg.RBX}, ""},
		{"LaterBaseNotWritten", "arm64", "NOOP; MOVD.P 8(%0), %1", ops{reg.RAX}, ops{reg.RBX}, "updates its base register %0"},
		{"WritebackNoBase", "arm64", "MOVD.P %0, %1", ops{reg.RAX}, ops{reg.RBX}, "no base register"},
		{"BaseNotRead", "arm64", "FSTPQ.P (%F0, %F0), 32(%1)", ops{reg.X0}, ops{reg.RAX}, "reads %1 for its address"},
		{"AddressNotRead", "arm64", "MOVD %0, (%1)", ops{reg.RAX}, ops{reg.RBX}, "reads %1 for its address"},
		{"IndexNotRead", "arm64", "MOVD (%0)(%1<<3), %1", ops{reg.RAX}, ops{reg.RBX}, "reads %1 for its address"},
		{"IndexNotReadAMD64", "amd64", "MOVQ (%0)(%1*8), %1", ops{reg.RAX}, ops{reg.RBX}, "reads %1 for its address"},
		{"LaterAddressNotRead", "arm64", "NOOP; MOVD (%0), %1", nil, ops{reg.RAX, reg.RBX}, "reads %0 for its address"},
		{"IndexRead", "arm64", "MOVD (%0)(%1<<3), %2", ops{reg.RAX, reg.RBX}, ops{reg.RBX}, ""},
		{"AddressWrittenEarlier", "arm64", "MOVD (%0), %1; MOVD (%1), %1", ops{reg.RAX}, ops{reg.RBX}, ""},
		{"AccumulatorNotRead", "arm64", "MADD %0, %2, %1, %2", ops{reg.RAX, reg.RBX}, ops{reg.RCX}, "reads %2, so it must be"},
		{"AccumulatorRead", "arm64", "MADD %0, %2, %1, %2", ops{reg.RAX, reg.RBX, reg.RCX}, ops{reg.RCX}, ""},
		{"StoredNotRead", "arm64", "STP (%1, %1), (%0)", ops{reg.RAX}, ops{reg.RBX}, "reads %1, so it must be"},
		{"ListNotRead", "arm64", "VTBL %0.B16, [%1.B16], %1.B16", ops{reg.X0}, ops{reg.X1}, "reads %1, so it must be"},
		{"SourceWrittenEarlier", "arm64", "MOVD (%0), %1; ADD %1, %0, %1", ops{reg.RAX}, ops{reg.RBX}, ""},
		{"LoadList", "arm64", "VLD1.P 32(%0), [%2.B16, %3.B16]", ops{reg.RAX}, ops{reg.RAX, reg.X1, reg.X2}, ""},
		{"StoreExclusive", "arm64", "STLXR %0, (%1), %2", ops{reg.RAX, reg.RBX}, ops{reg.RCX}, ""},
		{"DestinationNotWritten", "arm64", "ADD $1, %0, %0", ops{reg.RAX}, nil, "writes %0, so it must be"},
		{"PairNotWritten", "arm64", "LDP (%0), (%1, %2)", ops{reg.RAX, reg.RCX}, ops{reg.RBX}, "writes %1, so it must be"},
		{"ListNotWritten", "arm64", "VLD1 (%0), [%1.B16]", ops{reg.RAX, reg.X1}, nil, "writes %1, so it must be"},
		{"LaneNotWritten", "arm64", "VMOV %0, %1.D[1]", ops{reg.RAX, reg.X1}, nil, "writes %1, so it must be"},
		{"LaterDestinationNotWritten", "arm64", "CMP $1, %0; CSINC EQ, %0, %0, %0", ops{reg.RAX}, nil, "writes %0, so it must be"},
		{"Compare", "arm64", "CMP %0, %1", ops{reg.RAX, reg.RBX}, nil, ""},
		{"CompareNotRead", "arm64", "CMP %0, %1", ops{reg.RAX}, ops{reg.RBX}, "reads %1, so it must be"},
		{"CompareThenWriteNotRead", "arm64", "CMP $1, %0; CSET EQ, %0", nil, ops{reg.RAX}, "reads %0, so it must be"},
		{"CompareThenWrite", "arm64", "CMP $1, %0; CSET EQ, %0", ops{reg.RAX}, ops{reg.RAX}, ""},
		{"CompareWrittenEarlier", "arm64", "MOVD (%0), %1; CMP $1, %1; CSET EQ, %1", ops{reg.RAX}, ops{reg.RBX}, ""},
		{"CompareFloat", "arm64", "FCMPD %F0, %F1", ops{reg.X0, reg.X1}, nil, ""},
		{"ZeroCacheLine", "arm64", "DC ZVA, %0", ops{reg.RAX}, nil, ""},
		{"CompareAndSwap", "arm64", "CASALD %0, (%1), %2", ops{reg.RAX, reg.RBX, reg.RCX}, ops{reg.RAX}, ""},
		{"CompareAndSwapNotWritten", "arm64", "CASALD %0, (%1), %2", ops{reg.RAX, reg.RBX, reg.RCX}, nil, "writes %0, so it must be"},
		{"CompareAndSwapNewNotRead", "arm64", "CASALD %0, (%1), %3", ops{reg.RAX, reg.RBX}, ops{reg.RAX, reg.RCX}, "reads %3, so it must be"},
		{"StoreIndexedAMD64", "amd64", "MOVQ %0, 8(%1)(%2*8)", ops{reg.RAX, reg.RBX, reg.RCX}, nil, ""},
		{"GatherMaskNotWrittenAMD64", "amd64", "VPGATHERDD %0, (%1)(%2*4), %3", ops{reg.X0, reg.RAX, reg.X1}, ops{reg.X2}, "writes %0, so it must be"},
		{"Align", "arm64", "PCALIGN $32", nil, nil, "avo's PCALIGN"},
		{"AlignAMD64", "amd64", "PCALIGN $32", nil, nil, "avo's PCALIGN"},
		{"AlignLaterAMD64", "amd64", "PAUSE; PCALIGNMAX $32, $8", nil, nil, "avo's PCALIGN"},
		{"Zero", "arm64", "EOR %0, %0, %0", nil, ops{reg.RAX}, ""},
		{"ZeroVector", "arm64", "VEOR %0.B16, %0.B16, %0.B16", nil, ops{reg.X0}, ""},
		{"ZeroAMD64", "amd64", "VPXOR %0, %0, %0", nil, ops{reg.X0}, ""},
		{"ShiftedNotZero", "arm64", "EOR %0<<1, %0, %0", nil, ops{reg.RAX}, "reads %0, so it must be"},
		{"IncrementNotRead", "arm64", "ADD $1, %0, %0", nil, ops{reg.RAX}, "reads %0, so it must be"},
		{"DoubleNotRead", "arm64", "ADD %0, %0, %0", nil, ops{reg.RAX}, "reads %0, so it must be"},
		{"OnesAMD64", "amd64", "PCMPEQB %0, %0", nil, ops{reg.X0}, ""},
		{"OnesTernaryAMD64", "amd64", "VPTERNLOGD $0xff, %0, %0, %0", nil, ops{reg.Z0}, ""},
		{"TernaryNotReadAMD64", "amd64", "VPTERNLOGD $0x96, %0, %0, %0", nil, ops{reg.Z0}, "reads %0, so it must be"},
		{"OnesMaskAMD64", "amd64", "KXNORQ %0, %0, %0", nil, ops{reg.K1}, ""},
		{"CompareToMaskAMD64", "amd64", "VPCMPEQB %0, %0, %1", nil, ops{reg.Z0, reg.K1}, ""},
		{"GreaterAMD64", "amd64", "PCMPGTB %0, %0", nil, ops{reg.X0}, ""},
		{"XorSourceNotReadAMD64", "amd64", "XORQ %0, %1", nil, ops{reg.RAX, reg.RBX}, "reads %0, so it must be"},
		{"HorizontalNotReadAMD64", "amd64", "PHSUBD %0, %0", nil, ops{reg.X0}, "reads %0, so it must be"},
		{"FloatNotReadAMD64", "amd64", "SUBPD %0, %0", nil, ops{reg.X0}, "reads %0, so it must be"},
		{"Ones", "arm64", "ORN %0, %0, %0", nil, ops{reg.RAX}, ""},
		{"MultiplySubtractNotRead", "arm64", "MSUB %0, %0, %0, %0", nil, ops{reg.RAX}, "reads %0, so it must be"},
		{"ThreeWayXorNotRead", "arm64", "VEOR3 %0.B16, %0.B16, %0.B16, %0.B16", nil, ops{reg.X0}, "reads %0, so it must be"},
		{"SourceNotReadAMD64", "amd64", "VPADDD %0, %1, %1", ops{reg.X0}, ops{reg.X1}, "reads %1, so it must be"},
		{"TwoResultsAMD64", "amd64", "MULXQ %0, %2, %3", ops{reg.RBX, reg.RDX}, ops{reg.RAX, reg.RCX}, ""},
		{"NotZero", "arm64", "VEOR %0.B16, %1.B16, %1.B16", ops{reg.X0}, ops{reg.X1}, "reads %1, so it must be"},
		{"RegisterPair", "arm64", "LDP (%0), (%1, %2)", ops{reg.RAX}, ops{reg.RBX, reg.RCX}, ""},
		{"Newline", "arm64", "MOVD %0, %1\nRET", ops{reg.RAX}, ops{reg.RBX}, "single line"},
		{"Comment", "arm64", "MOVD %0, %1 // copy", ops{reg.RAX}, ops{reg.RBX}, "comment"},
		{"Directive", "arm64", "#define X", nil, nil, "not an instruction name"},
		{"Empty", "arm64", "", nil, nil, "not an instruction name"},
		{"BranchARM64", "arm64", "CBZ %0, loop", ops{reg.RAX}, nil, "control flow"},
		{"BranchAMD64", "amd64", "ADDQ %0, %1; JNE loop", ops{reg.RAX}, ops{reg.RBX}, "control flow"},
		{"CallARM64", "arm64", "BL runtime·memmove(SB)", nil, nil, "control flow"},
		{"TransactionAMD64", "amd64", "XBEGIN loop", nil, nil, "control flow"},
		{"FarJumpAMD64", "amd64", "LJMP x", nil, nil, "control flow"},
		{"FarReturnAMD64", "amd64", "RETFQ", nil, nil, "control flow"},
		{"DuffCopyAMD64", "amd64", "DUFFCOPY $0", ops{reg.RSI, reg.RDI}, nil, "control flow"},
		{"HypervisorCallARM64", "arm64", "HVC $0", nil, nil, "control flow"},
		{"SignLinkRegister", "arm64", "PACIASP", nil, nil, "does not name"},
		{"AuthenticateR17", "arm64", "AUTIA1716", nil, nil, "does not name"},
		{"PushAMD64", "amd64", "PUSHQ %0", ops{reg.RAX}, nil, "stack pointer"},
		{"AdjustStackAMD64", "amd64", "ADJSP $8", nil, nil, "stack pointer"},
		{"PopFlagsAMD64", "amd64", "POPFQ", nil, nil, "stack pointer"},
		{"PopulationCountAMD64", "amd64", "POPCNTQ %0, %1", ops{reg.RAX}, ops{reg.RBX}, ""},
		{"Text", "arm64", "TEXT ·x(SB), $0-0", nil, nil, "directive"},
		{"PCRelative", "arm64", "ADR 2(PC), %0", nil, ops{reg.RAX}, "names register PC"},
		{"OutOfRange", "arm64", "MOVD %0, %2", ops{reg.RAX}, ops{reg.RBX}, "%2 has no operand"},
		{"FViewOfGP", "arm64", "FMOVD %F0, %1", ops{reg.RAX}, ops{reg.RBX}, "only for arm64 vector"},
		{"FViewOnAMD64", "amd64", "MOVOU %F0, %1", ops{reg.X0}, ops{reg.X1}, "only for arm64 vector"},
		{"StrayPercent", "arm64", "MOVD %s, %0", ops{reg.RAX}, nil, "operand number"},
		{"NamedARM64", "arm64", "ADD $1, R15, %0", nil, ops{reg.RAX}, "names register R15"},
		{"NumberedARM64", "arm64", "MOVD R(15), %0", nil, ops{reg.RAX}, "names register R("},
		{"NamedSVE", "arm64", "ZEOR Z0.D, Z0.D, Z0.D", nil, nil, "names register Z0"},
		{"NamedPredicate", "arm64", "PPTRUE P1.D", nil, nil, "names register P1"},
		{"NamedPredicateCounter", "arm64", "PPTRUE PN8.D", nil, nil, "names register PN8"},
		{"NamedAMD64", "amd64", "MOVOU X3, (%0)", ops{reg.RAX}, nil, "names register X3"},
		{"NamedIndexAMD64", "amd64", "MOVQ (%0)(CX*1), %1", ops{reg.RAX}, ops{reg.RBX}, "names register CX"},
		{"RangeAMD64", "amd64", "V4FMADDPS (%0), [%1-%2], %3", ops{reg.RAX, reg.Z0, reg.Z3, reg.Z4}, ops{reg.Z4}, "uses registers between"},
		{"SpacedRangeAMD64", "amd64", "V4FMADDPS (%0), [%1 - %2], %3", ops{reg.RAX, reg.Z0, reg.Z3, reg.Z4}, ops{reg.Z4}, "uses registers between"},
		{"RangeARM64", "arm64", "VLD1 (%0), [%1.B16-%2.B16]", ops{reg.RAX}, ops{reg.X0, reg.X3}, "uses registers between"},
		{"NegativeOffset", "arm64", "VST1.P [%0.B16, %1.B16], 32(%2); MOVD -8(%2), %4", ops{reg.X0, reg.X1, reg.RAX}, ops{reg.RAX, reg.RBX}, ""},
		{"UnusedOperand", "arm64", "MOVD %0, (%0)", ops{reg.RAX, reg.RBX}, nil, "%1 is not used"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ir.NewNative(c.arch, c.text, c.reads, c.writes)
			switch {
			case c.err == "" && err != nil:
				t.Fatal(err)
			case c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)):
				t.Fatalf("error %v; want one containing %q", err, c.err)
			}
		})
	}
}

// TestNativeSources checks the premise of requiring all operands but the last
// among the reads: that no amd64 instruction only writes one of them, but MULX.
func TestNativeSources(t *testing.T) {
	for _, i := range inst.Instructions {
		for _, f := range i.Forms {
			for k, op := range f.Operands {
				if k < len(f.Operands)-1 && op.Action == inst.W && !strings.HasPrefix(i.Opcode, "MULX") {
					t.Errorf("%s only writes operand %d of %d", i.Opcode, k, len(f.Operands))
				}
			}
		}
	}
}

// TestNativeResults checks, for every form of every amd64 instruction, that the
// registers it writes have to be among the writes, and no others.
func TestNativeResults(t *testing.T) {
	gps := []operand.Op{reg.RAX, reg.RBX, reg.RCX, reg.RDX, reg.RSI, reg.RDI}
	checked := 0
	for _, i := range inst.Instructions {
		for _, f := range i.Forms {
			text, writes := nativeForm(i.Opcode, f, gps)
			reads := gps[:len(f.Operands)]
			_, err := ir.NewNative("amd64", text, reads, writes)
			if err != nil {
				if s := err.Error(); !strings.Contains(s, "control flow") && !strings.Contains(s, "stack pointer") && !strings.Contains(s, "avo's PCALIGN") {
					t.Error(err)
				}
				continue
			}
			for k := range writes {
				checked++
				if _, err := ir.NewNative("amd64", text, reads, slices.Delete(slices.Clone(writes), k, k+1)); err == nil {
					t.Errorf("%s: accepted without write %d of %d", text, k, len(writes))
				}
			}
		}
	}
	if checked == 0 {
		t.Error("checked nothing")
	}
}

// TestNativeLastRead checks, for every form of every amd64 instruction that only
// reads its last operand, that a register there has to be among the reads.
func TestNativeLastRead(t *testing.T) {
	gps := []operand.Op{reg.RAX, reg.RBX, reg.RCX, reg.RDX, reg.RSI, reg.RDI}
	checked := 0
	for _, i := range inst.Instructions {
		for _, f := range i.Forms {
			last := len(f.Operands) - 1
			text, writes := nativeForm(i.Opcode, f, gps)
			if last < 0 || f.Operands[last].Action != inst.R || !strings.HasSuffix(text, fmt.Sprintf(" %%%d", last)) {
				continue
			}
			if _, err := ir.NewNative("amd64", text, gps[:last+1], writes); err != nil {
				continue // refused for another reason
			}
			checked++
			if _, err := ir.NewNative("amd64", text, gps[:last], append(slices.Clone(gps[last:last+1]), writes...)); err == nil {
				t.Errorf("%s: accepted with operand %d only written", text, last)
			}
		}
	}
	if checked == 0 {
		t.Error("checked nothing")
	}
}

// nativeForm returns native text for a form of an instruction, with ops for its
// operands, and those of them that are registers it writes.
func nativeForm(opcode string, f inst.Form, ops []operand.Op) (text string, writes []operand.Op) {
	var args []string
	for k, op := range f.Operands {
		switch {
		case strings.HasPrefix(op.Type, "imm"), strings.HasPrefix(op.Type, "rel"), op.Type == "1", op.Type == "3":
			args = append(args, "$1")
		case strings.HasPrefix(op.Type, "m"), strings.HasPrefix(op.Type, "vm"):
			args = append(args, fmt.Sprintf("8(%%%d)", k))
		default:
			args = append(args, fmt.Sprintf("%%%d", k))
			// The database says that AVX-512 gathers and scatters only read
			// their mask, but they clear it.
			mask := strings.HasPrefix(op.Type, "k") && (strings.Contains(opcode, "GATHER") || strings.Contains(opcode, "SCATTER"))
			if mask || op.Action.ContainsAny(inst.W) {
				writes = append(writes, ops[k])
			}
		}
	}
	return opcode + " " + strings.Join(args, ", "), writes
}

// TestNativeConsecutive checks that register lists which the assembler would
// refuse are errors.
func TestNativeConsecutive(t *testing.T) {
	type ops = []operand.Op
	cases := []struct {
		name  string
		text  string
		reads ops
		ok    bool
	}{
		{"List", "VST1 [%0.B16, %1.B16], (%2)", ops{reg.X1, reg.X2, reg.RAX}, true},
		{"Single", "VST1 [%0.B16], (%1)", ops{reg.X1, reg.RAX}, true},
		{"Wraps", "VST1 [%0.B16, %1.B16], (%2)", ops{reg.X31, reg.X0, reg.RAX}, true},
		{"Reversed", "VST1 [%0.B16, %1.B16], (%2)", ops{reg.X2, reg.X1, reg.RAX}, false},
		{"Gap", "VST1 [%0.B16, %1.B16, %2.B16], (%3)", ops{reg.X1, reg.X2, reg.X4, reg.RAX}, false},
		{"Pair", "STP (%0, %1), (%2)", ops{reg.R9, reg.R12, reg.RAX}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			i, err := ir.NewNative("arm64", c.text, c.reads, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := i.Native.Format("arm64", i.Operands, arm64TestName); (err == nil) != c.ok {
				t.Errorf("Format error %v; want one: %v", err, !c.ok)
			}
		})
	}
	for _, c := range []struct {
		first, second reg.Register
		ok            bool
	}{
		{reg.R8, reg.R9, true},
		{reg.R8, reg.R10, false},
		{reg.R9, reg.R10, false},
	} {
		i, err := ir.NewNative("arm64", "CASPD (%0, %1), (%2), (%0, %1)", ops{c.first, c.second, reg.RAX}, ops{c.first, c.second})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := i.Native.Format("arm64", i.Operands, arm64TestName); (err == nil) != c.ok {
			t.Errorf("CASPD of %s and %s: error %v; want one: %v", c.first.Asm(), c.second.Asm(), err, !c.ok)
		}
	}
}

// arm64TestName names registers by their x86 numbers.
func arm64TestName(r reg.Register, _ byte) string {
	prefix := "R"
	if r.Kind() == reg.KindVector {
		prefix = "V"
	}
	return fmt.Sprint(prefix, reg.ToPhysical(r).PhysicalIndex())
}

func TestNativeFormat(t *testing.T) {
	i, err := ir.NewNative("amd64", "MOVQ %0, %1; ADDQ %1, %1", []operand.Op{reg.RAX}, []operand.Op{reg.RBX})
	if err != nil {
		t.Fatal(err)
	}
	name := func(r reg.Register, _ byte) string { return r.Asm() }
	got, err := i.Native.Format("amd64", i.Operands, name)
	if want := [][2]string{{"MOVQ", "AX, BX"}, {"ADDQ", "BX, BX"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Format = %q, %v; want %q", got, err, want)
	}
	if _, err := i.Native.Format("arm64", i.Operands, name); err == nil {
		t.Error("formatted an amd64 instruction as arm64")
	}
}
