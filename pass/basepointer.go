package pass

import (
	"fmt"
	"slices"
	"strings"

	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

// VerifyBasePointer rejects a CALL that a value written to the base pointer
// register may reach, if what it calls may be a Go function.
//
// On amd64, that register holds the frame pointer in Go code. The execution
// tracer and the block and mutex profilers follow it from one frame to the next,
// and crash the program if it is anything else. That the register is restored when
// the function returns does not help during the call.
//
// Assembly does not need it, so calls of functions in this file are fine unless
// those in turn call others. Loading the register from the stack counts as
// restoring it. It has to be saved again after each CALL, as the stack may have
// moved, which this does not check.
//
// Virtual registers need no check: AllocateRegisters does not use the base
// pointer for them in a function with a CALL.
//
// It requires the control flow graph.
func VerifyBasePointer(f *ir.File) error {
	internal := callsWithinFile(f)
	for _, fn := range f.Functions() {
		if call := reachedWithoutFramePointer(fn, internal); call != nil {
			return fmt.Errorf("function %s: CALL %s: BP may not hold the frame pointer, which a Go function needs; save it to memory from AllocLocal before overwriting it, again after each CALL, and load it before the next",
				fn.Name, call.Operands[0].Asm())
		}
	}
	return nil
}

// reachedWithoutFramePointer returns a call to a function that is not in
// internal, which a value written to the base pointer register in fn may reach.
func reachedWithoutFramePointer(fn *ir.Function, internal map[string]bool) *ir.Instruction {
	var visit []*ir.Instruction
	for _, i := range fn.Instructions() {
		if writesBasePointer(i) && !restoresBasePointer(i) {
			visit = append(visit, i.Succ...)
		}
	}
	visited := map[*ir.Instruction]bool{}
	for len(visit) > 0 {
		i := visit[len(visit)-1]
		visit = visit[:len(visit)-1]
		if i == nil || visited[i] {
			continue
		}
		visited[i] = true
		if isCall(i) && !internal[callee(i)] {
			return i
		}
		if !writesBasePointer(i) {
			visit = append(visit, i.Succ...)
		}
	}
	return nil
}

// callsWithinFile returns the names of the functions in f that call none outside
// of it, directly or through others.
func callsWithinFile(f *ir.File) map[string]bool {
	internal := map[string]bool{}
	for _, fn := range f.Functions() {
		internal[symbolName(fn.Name)] = true
	}
	for changed := true; changed; {
		changed = false
		for _, fn := range f.Functions() {
			name := symbolName(fn.Name)
			leaves := slices.ContainsFunc(fn.Instructions(), func(i *ir.Instruction) bool {
				return isCall(i) && !internal[callee(i)]
			})
			if leaves && internal[name] {
				delete(internal, name)
				changed = true
			}
		}
	}
	return internal
}

func isCall(i *ir.Instruction) bool { return i.Opcode == "CALL" }

// callee returns the name of the function that a CALL is to, or an empty string
// if it is not to the start of a symbol.
func callee(i *ir.Instruction) string {
	target, ok := i.Operands[0].(operand.LabelRef)
	if !ok {
		return ""
	}
	name, ok := strings.CutSuffix(string(target), "(SB)")
	if !ok {
		return ""
	}
	return symbolName(strings.TrimSuffix(name, "+0"))
}

// symbolName returns the name of a symbol without what marks it as one of this
// package or file.
func symbolName(s string) string {
	return strings.TrimSuffix(strings.TrimPrefix(s, "·"), "<>")
}

func writesBasePointer(i *ir.Instruction) bool {
	for _, r := range i.OutputRegisters() {
		if p := reg.ToPhysical(r); p != nil && (p.Info()&reg.BasePointer) != 0 {
			return true
		}
	}
	return false
}

// restoresBasePointer reports whether i, which writes the base pointer register,
// loads all of it from the stack.
func restoresBasePointer(i *ir.Instruction) bool {
	switch i.Opcode {
	case "POPQ":
		return true
	case "MOVQ":
		m, ok := i.Operands[0].(operand.Mem)
		return ok && m.Index == nil && (m.Base == reg.StackPointer || m.Base == reg.RSP)
	}
	return false
}
