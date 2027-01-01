package build

import "testing"

func TestPackageLoadsAMD64Files(t *testing.T) {
	t.Setenv("GOARCH", "arm64")

	c := NewContext()
	c.Package("./testdata/arch")
	c.Implement("Add")
	if _, err := c.Result(); err != nil {
		t.Fatal(err)
	}
}
