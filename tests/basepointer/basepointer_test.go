package basepointer

import (
	"io"
	"runtime"
	"runtime/debug"
	"runtime/trace"
	"testing"
	"time"
)

//go:generate go run asm.go -out basepointer.s -stubs stub.go

var _ = any(goBlock) // called from assembly

// goBlock does what makes the execution tracer and the block profiler record a
// stack trace.
func goBlock() {
	done := make(chan struct{})
	go func() {
		time.Sleep(time.Millisecond)
		close(done)
	}()
	<-done
}

// useStack makes the stack grow to at least n KiB.
//
//go:noinline
func useStack(n int) byte {
	var b [1024]byte
	b[n] = byte(n)
	if n == 0 {
		return 0
	}
	return useStack(n-1) + b[n]
}

func TestRestored(t *testing.T) {
	// The runtime cannot yet tell whether the local of Restored holds a pointer, and
	// fails if the garbage collector runs or the stack grows during the call.
	defer debug.SetGCPercent(debug.SetGCPercent(-1))
	useStack(100)

	runtime.SetBlockProfileRate(1)
	defer runtime.SetBlockProfileRate(0)
	if err := trace.Start(io.Discard); err != nil {
		t.Skip(err) // already tracing
	}
	defer trace.Stop()
	if got := Restored(0xfff); got != 0x1000 {
		t.Errorf("got %#x; expect 0x1000", got)
	}
}
