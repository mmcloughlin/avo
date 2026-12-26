//go:build !amd64 || purego

package buildtags

// Double returns twice x.
func Double(x uint64) uint64 { return x + x }
