package pass_test

import (
	"slices"
	"testing"

	"github.com/mmcloughlin/avo/attr"
	"github.com/mmcloughlin/avo/ir"
	"github.com/mmcloughlin/avo/pass"
)

func TestIncludeHeaders(t *testing.T) {
	const text, data = "textflag.h", "funcdata.h"
	cases := []struct {
		Name            string
		Attributes      attr.Attribute
		NoLocalPointers bool
		Includes        []string
		Expect          []string
	}{
		{"None", 0, false, nil, nil},
		{"Text", attr.NOSPLIT, false, nil, []string{text}},
		{"Data", 0, true, nil, []string{data}},
		{"Both", attr.NOSPLIT, true, nil, []string{text, data}},
		{"Present", attr.NOSPLIT, true, []string{data, text}, []string{data, text}},
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			f := ir.NewFile()
			f.Includes = c.Includes
			for _, name := range []string{"a", "b"} {
				fn := ir.NewFunction(name)
				fn.Attributes = c.Attributes
				fn.NoLocalPointers = c.NoLocalPointers
				f.AddSection(fn)
			}
			p := pass.Concat(pass.Func(pass.IncludeTextFlagHeader), pass.Func(pass.IncludeFuncDataHeader))
			if err := p.Execute(f); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(f.Includes, c.Expect) {
				t.Errorf("includes %q; expect %q", f.Includes, c.Expect)
			}
		})
	}
}
