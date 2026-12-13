// Package arm64fuzz tests the EXPERIMENTAL arm64 lowering printer with random
// programs. It generates them, assembles each for amd64 and arm64, runs both, and
// compares everything they leave in registers, stack slots and memory.
//
// Package arm64lower checks chosen cases against references written in Go. Here
// amd64 itself is the reference, so any combination of instructions can be
// tested, and those that the printer accepts are found by trying them all.
package arm64fuzz
