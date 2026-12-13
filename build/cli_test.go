package build

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mmcloughlin/avo/operand"
	"github.com/mmcloughlin/avo/reg"
)

// TestFailedRunKeepsFiles checks that nothing is written unless everything can
// be. An empty stub file would stop the next run from loading the package.
func TestFailedRunKeepsFiles(t *testing.T) {
	ok := func(ctx *Context) { ctx.RET() }
	cases := []struct {
		Name  string
		Build func(ctx *Context)
		Error bool
	}{
		{"Success", ok, false},
		{"BadOperands", func(ctx *Context) { ctx.MOVB(reg.AX, reg.AX) }, true},
		{"UnknownLabel", func(ctx *Context) { ctx.JMP(operand.LabelRef("nowhere")) }, true},
		{"InvalidStub", func(ctx *Context) { ctx.Pragma("x\n]") }, true},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			dir := t.TempDir()
			const before = "before"
			files := []string{filepath.Join(dir, "stub.go"), filepath.Join(dir, "x.s")}
			for _, name := range files {
				if err := os.WriteFile(name, []byte(before), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			f := NewFlags(fs)
			args := []string{"-out", files[1], "-stubs", files[0], "-log", filepath.Join(dir, "log")}
			if err := fs.Parse(args); err != nil {
				t.Fatal(err)
			}
			ctx := NewContext()
			ctx.Function("f")
			c.Build(ctx)
			if status := Main(f.Config(), ctx); (status != 0) != c.Error {
				t.Errorf("exit status %d; expect error: %v", status, c.Error)
			}
			for _, name := range files {
				b, err := os.ReadFile(name)
				if err != nil {
					t.Fatal(err)
				}
				if kept := string(b) == before; kept != c.Error || len(b) == 0 {
					t.Errorf("%s: %q", filepath.Base(name), b)
				}
			}
		})
	}
}

// TestUnwritableOutput checks that an output that cannot be created is reported.
func TestUnwritableOutput(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "log")
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	f := NewFlags(fs)
	if err := fs.Parse([]string{"-out", filepath.Join(dir, "none", "x.s"), "-log", log}); err != nil {
		t.Fatal(err)
	}
	if status := Main(f.Config(), NewContext()); status == 0 {
		t.Error("no error")
	}
	if b, err := os.ReadFile(log); err != nil || !strings.Contains(string(b), "x.s") {
		t.Errorf("log %q, %v", b, err)
	}
}
