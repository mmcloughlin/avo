package calls

import (
	"runtime"
	"testing"
)

//go:generate go run asm.go -out calls.s -stubs stub.go

// What a function does before it returns.
const (
	nothing = iota
	collect
	grow
)

func disturb(how int) {
	switch how {
	case collect:
		runtime.GC() //nolint:revive // the point of the test
	case grow:
		useStack(200)
	}
}

//go:noinline
func useStack(n int) byte {
	var b [1024]byte
	b[n] = byte(n)
	if n == 0 {
		return 0
	}
	return useStack(n-1) + b[n]
}

var _ = []any{goAdd, goIncrement, goCollect} // called from assembly

func goAdd(x uint64, how int) uint64 {
	disturb(how)
	return x + 1
}

func goIncrement(p *uint64, how int) {
	disturb(how)
	*p++
}

func goCollect() {
	disturb(collect)
	disturb(grow)
}

// onNewStack runs f on a new goroutine, whose stack is small.
func onNewStack(f func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	<-done
}

func TestCallGo(t *testing.T) {
	for _, how := range []int{nothing, collect, grow} {
		onNewStack(func() {
			if got := CallGo(5, how); got != 11 {
				t.Errorf("CallGo(5, %d) = %d; expect 11", how, got)
			}
		})
		onNewStack(func() {
			var onStack uint64
			CallGoPointer(&onStack, how)
			if onStack != 101 {
				t.Errorf("CallGoPointer(_, %d) set %d; expect 101", how, onStack)
			}
		})
	}
	onNewStack(CallGoNoLocals)
}
