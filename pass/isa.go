package pass

import (
	"slices"
	"sort"
	"strings"

	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/reg"
)

// RequiredISAExtensions determines ISA extensions required for the given
// function. Populates the ISA field.
func RequiredISAExtensions(fn *ir.Function) error {
	// Collect ISA set.
	set := map[string]bool{}
	for _, i := range fn.Instructions() {
		for _, isa := range i.ISA {
			set[isa] = true
		}
		// The instruction table only has what the VEX encoding requires, if there
		// is one. These registers need EVEX. For some instructions that also takes
		// AVX512BW, but there is no CPU that has AVX512VL without it.
		if slices.ContainsFunc(i.Registers(), func(r reg.Register) bool { return needsAVX512(r) && r.Size() < 64 }) {
			set["AVX512F"], set["AVX512VL"] = true, true
		}
	}

	if len(set) == 0 {
		return nil
	}

	// Populate the function's ISA field with the unique sorted list.
	for isa := range set {
		fn.ISA = append(fn.ISA, isa)
	}
	sort.Strings(fn.ISA)

	return nil
}

// has32VectorRegisters reports whether fn can use all vector registers. That takes
// AVX-512, which a function should not need only because of register allocation.
func has32VectorRegisters(fn *ir.Function) bool {
	return slices.ContainsFunc(fn.Instructions(), func(i *ir.Instruction) bool {
		return slices.ContainsFunc(i.ISA, func(isa string) bool { return strings.HasPrefix(isa, "AVX512") }) ||
			slices.ContainsFunc(i.Registers(), needsAVX512)
	})
}

// needsAVX512 reports whether r is one of the vector registers that take AVX-512.
func needsAVX512(r reg.Register) bool {
	p := reg.ToPhysical(r)
	return p != nil && p.Kind() == reg.KindVector && p.PhysicalIndex() >= 16
}
