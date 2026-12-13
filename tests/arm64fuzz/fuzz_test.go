package arm64fuzz

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/mmcloughlin/avo/attr"
	"github.com/mmcloughlin/avo/internal/test"
	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/printer"
)

var (
	seed        = flag.Int64("seed", 1, "seed of the first program")
	numPrograms = flag.Int("programs", 200, "number of programs")
	emulator    = flag.String("arm64exec", "qemu-aarch64", "command that runs an arm64 executable, given as its argument")
)

// TestPrograms checks that random programs do the same on amd64 and arm64.
//
// It needs an amd64 machine, and something to run arm64 executables with. To run
// many programs, a script that copies its argument to an arm64 machine and runs
// it there is faster than qemu:
//
//	go test ./tests/arm64fuzz -programs 5000 -seed 1000 -arm64exec ./run-on-arm64.sh
func TestPrograms(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("requires linux/amd64")
	}
	if _, err := exec.LookPath(*emulator); err != nil {
		t.Skipf("cannot run arm64 executables: %v", err)
	}

	seeds, files := generate(t)
	reference := assemble(t, "amd64", seeds, files["amd64"], printer.NewGoAsm(printer.Config{Name: "arm64fuzz"}))
	want := run(t, "", reference)
	for _, v := range []struct {
		name string
		cfg  printer.Config
	}{
		{"default", printer.Config{Name: "arm64fuzz"}},
		{"optimized", arm64Config},
	} {
		t.Run(v.name, func(t *testing.T) {
			exe := assemble(t, "arm64", seeds, files["arm64"], printer.NewARM64Asm(v.cfg))
			got := run(t, *emulator, exe)
			if len(got) != len(want) {
				t.Fatalf("got results of %d programs; expect %d", len(got), len(want))
			}
			failed := 0
			for i := range want {
				if got[i] == want[i] {
					continue
				}
				if failed++; failed > 5 {
					t.Errorf("seed %d fails too", seeds[i])
					continue
				}
				name := functionName(seeds[i])
				t.Errorf("seed %d: %s", seeds[i], difference(run(t, *emulator, exe, name), run(t, "", reference, name)))
			}
		})
	}
}

// functionName returns the name of the program of a seed.
func functionName(seed int64) string { return fmt.Sprintf("program%d", seed) }

// difference describes the first difference between the results of a program.
func difference(arm64, amd64 []string) string {
	for i := range min(len(arm64), len(amd64)) {
		if arm64[i] != amd64[i] {
			return fmt.Sprintf("\narm64: %s\namd64: %s", arm64[i], amd64[i])
		}
	}
	return "results differ only if other programs run first"
}

// generate returns the programs for each architecture, compiled, and their
// seeds. Seeds whose program the lowering refuses as a whole are left out.
func generate(t *testing.T) (seeds []int64, files map[string]*ir.File) {
	t.Helper()
	findForms()
	type result struct{ amd64, arm64 *ir.Function }
	results := make([]result, *numPrograms)
	var wg sync.WaitGroup
	limit := make(chan struct{}, runtime.GOMAXPROCS(0))
	for i := range results {
		wg.Go(func() {
			limit <- struct{}{}
			defer func() { <-limit }()
			s := *seed + int64(i)
			f, err := lower(newProgram(functionName(s), s, "arm64").Context)
			if err != nil {
				t.Logf("seed %d: not lowered: %v", s, err)
				return
			}
			g, err := compile(newProgram(functionName(s), s, "amd64").Context)
			if err != nil {
				t.Errorf("seed %d: %v", s, err)
				return
			}
			results[i] = result{amd64: g.Functions()[0], arm64: f.Functions()[0]}
		})
	}
	wg.Wait()

	files = map[string]*ir.File{"amd64": newFile(), "arm64": newFile()}
	for i, r := range results {
		if r.arm64 != nil && r.amd64 != nil {
			seeds = append(seeds, *seed+int64(i))
			files["amd64"].AddSection(r.amd64)
			files["arm64"].AddSection(r.arm64)
		}
	}
	if 2*len(seeds) < *numPrograms {
		t.Fatalf("only %d of %d programs can be lowered", len(seeds), *numPrograms)
	}
	return seeds, files
}

// newFile returns a file with the global that programs use.
func newFile() *ir.File {
	f := ir.NewFile()
	f.Includes = []string{"textflag.h"}
	table := ir.NewStaticGlobal("table")
	table.Attributes = attr.RODATA | attr.NOPTR
	for i := range 8 {
		if err := table.AddDatum(ir.NewDatum(8*i, operand.U64(0x0123456789abcdef*uint64(2*i+1)))); err != nil {
			panic(err)
		}
	}
	f.AddSection(table)
	return f
}

// assemble builds an executable of the programs in f.
func assemble(t *testing.T, arch string, seeds []int64, f *ir.File, p printer.Printer) string {
	t.Helper()
	asm, err := p.Print(f)
	if err != nil {
		t.Fatal(err)
	}
	main, err := os.ReadFile("testdata/main.go")
	if err != nil {
		t.Fatal(err)
	}
	var stubs, table bytes.Buffer
	for _, s := range seeds {
		name := functionName(s)
		fmt.Fprintf(&stubs, "//go:noescape\nfunc %s(st *state, a, b uint64)\n\n", name)
		fmt.Fprintf(&table, "\t{%q, %d, %s},\n", name, s, name)
	}
	dir := t.TempDir()
	for name, content := range map[string][]byte{
		"go.mod":                  []byte("module fuzz\n\ngo 1.23\n"),
		"main.go":                 main,
		"programs.go":             fmt.Appendf(nil, "package main\n\n%svar programs = []program{\n%s}\n", &stubs, &table),
		"programs_" + arch + ".s": asm,
		"callee_" + arch + ".s":   callee(arch),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(test.GoTool(), "build", "-o", "fuzz", ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v\n%s", arch, err, out)
	}
	return filepath.Join(dir, "fuzz")
}

// run runs a command, with another to run it if not empty, and returns the lines
// it prints.
func run(t *testing.T, with string, command ...string) []string {
	t.Helper()
	if with != "" {
		command = append([]string{with}, command...)
	}
	cmd := exec.Command(command[0], command[1:]...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v: %v\n%s", command, err, &stderr)
	}
	return strings.Split(strings.TrimSpace(string(out)), "\n")
}

// TestVariety checks that what the lowering does with the programs includes its
// less common features. Otherwise the programs may all do the same, but only
// because they are too simple.
func TestVariety(t *testing.T) {
	_, files := generate(t)
	asm, err := lowerFile(files["arm64"])
	if err != nil {
		t.Fatal(err)
	}
	asm = bytes.Join(bytes.Fields(asm), []byte(" ")) // undo alignment
	for _, want := range []string{
		"BFI", "CSEL VS", "CSELW", "CSET", "CSINC", "BLO", "BHI", "BMI", "BVC",
		"CMNW", "TSTW", "TBNZ", "TBZ", // flags
		"MADD", "UBFX", "FLDPQ", "FSTPQ", "VCNT", "SMULH", "UMULH", // merged or more than one instruction
		"PCALIGN", "PRFM", "LDP", "MOVD.P", "(R15)", "R16",
		"CALL", "R17", "R19", "R26", "MOVD R19, ", "(RSP), R19", // promotion, also over calls
	} {
		if !bytes.Contains(asm, []byte(want)) {
			t.Errorf("no program is lowered to %s", want)
		}
	}
}

// callee returns the function that programs call (see testdata/main.go). Where it
// stores registers, they are in the order of the amd64 encoding on both
// architectures, since the lowering should call it with the same in each.
func callee(arch string) []byte {
	var b bytes.Buffer
	add := func(format string, args ...any) { fmt.Fprintf(&b, "\t"+format+"\n", args...) }
	fmt.Fprintf(&b, "#include \"textflag.h\"\n\nTEXT ·callee(SB), NOSPLIT, $0-32\n")

	names := []string{"AX", "CX", "DX", "BX", "", "BP", "SI", "DI", "R8", "R9", "R10", "R11", "R12", "R13", "R14", "R15"}
	mov := "MOVQ"
	if arch == "arm64" {
		names = []string{"R0", "R1", "R2", "R3", "", "R4", "R5", "R6", "R7", "R8", "R9", "R10", "R11", "R12", "R13", "R14"}
		mov = "MOVD"
	}
	var sources []string
	for i, r := range names {
		if r != "" {
			add("%s %s, ·registers+%d(SB)", mov, r, 8*i)
			sources = append(sources, fmt.Sprintf("·registers+%d(SB)", 8*i))
		}
	}
	sources = append(sources, "a+0(FP)", "b+8(FP)", "c+16(FP)", "d+24(FP)")
	hash, prime, tmp := names[0], names[1], names[2]
	add("%s ·called(SB), %s", mov, hash)
	add("%s $1099511628211, %s", mov, prime)
	for _, s := range sources {
		add("%s %s, %s", mov, s, tmp)
		if arch == "arm64" {
			add("EOR %s, %s", tmp, hash)
			add("MUL %s, %s", prime, hash)
		} else {
			add("XORQ %s, %s", tmp, hash)
			add("IMULQ %s, %s", prime, hash)
		}
		add("%s $17, %s", map[string]string{"amd64": "RORQ", "arm64": "ROR"}[arch], hash)
	}
	add("%s %s, ·called(SB)", mov, hash)
	add("%s %s, a+0(FP)", mov, hash)
	add("%s %s, c+16(FP)", mov, prime)

	if arch == "arm64" { // all but the platform register, the last ones, which Go reserves, and R27
		names = nil
		for r := range 27 {
			if r != 18 {
				names = append(names, fmt.Sprintf("R%d", r))
			}
		}
		for v := range 32 {
			add("VMOVI $85, V%d.B16", v)
		}
	} else {
		for x := range 16 {
			add("PCMPEQB X%d, X%d", x, x)
		}
	}
	for i, r := range names {
		if r != "" {
			add("%s $%d, %s", mov, 0xdead00+i, r)
		}
	}
	add("RET")
	return b.Bytes()
}
