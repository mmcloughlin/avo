package buildtags

import (
	"testing"
	"testing/quick"
)

func TestDouble(t *testing.T) {
	expect := func(x uint64) uint64 { return 2 * x }
	if err := quick.CheckEqual(Double, expect, nil); err != nil {
		t.Fatal(err)
	}
}
