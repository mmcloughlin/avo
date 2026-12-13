package build

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestStubsToStdout checks that stubs can be written to stdout after assembly,
// whether or not -out says that the latter goes there too.
func TestStubsToStdout(t *testing.T) {
	for _, args := range []string{"-stubs -", "-out - -stubs -"} {
		t.Run(args, func(t *testing.T) {
			filename := filepath.Join(t.TempDir(), "stdout")
			f, err := os.Create(filename)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			defer func(stdout *os.File) { os.Stdout = stdout }(os.Stdout)
			os.Stdout = f

			fs := flag.NewFlagSet("test", flag.ContinueOnError)
			flags := NewFlags(fs)
			if err := fs.Parse(strings.Fields(args)); err != nil {
				t.Fatal(err)
			}
			ctx := NewContext()
			ctx.Function("answer")
			ctx.RET()
			if status := Main(flags.Config(), ctx); status != 0 {
				t.Fatalf("exit status %d", status)
			}

			got, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			for _, want := range []string{"TEXT ·answer(SB)", "func answer()"} {
				if !strings.Contains(string(got), want) {
					t.Errorf("no %q in stdout:\n%s", want, got)
				}
			}
		})
	}
}
