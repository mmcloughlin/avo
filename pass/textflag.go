package pass

import (
	"slices"

	"github.com/mmcloughlin/avo/attr"
	"github.com/mmcloughlin/avo/ir"
)

// IncludeTextFlagHeader includes textflag.h if necessary.
func IncludeTextFlagHeader(f *ir.File) error {
	if requirestextflags(f) {
		include(f, "textflag.h")
	}
	return nil
}

// IncludeFuncDataHeader includes funcdata.h if necessary.
func IncludeFuncDataHeader(f *ir.File) error {
	for _, fn := range f.Functions() {
		if fn.NoLocalPointers {
			include(f, "funcdata.h")
			break
		}
	}
	return nil
}

// include adds a header to f unless it is there already.
func include(f *ir.File, header string) {
	if !slices.Contains(f.Includes, header) {
		f.Includes = append(f.Includes, header)
	}
}

// requirestextflags returns whether the file uses flags in the textflags.h header.
func requirestextflags(f *ir.File) bool {
	for _, s := range f.Sections {
		var a attr.Attribute
		switch s := s.(type) {
		case *ir.Function:
			a = s.Attributes
		case *ir.Global:
			a = s.Attributes
		}
		if a.ContainsTextFlags() {
			return true
		}
	}
	return false
}
